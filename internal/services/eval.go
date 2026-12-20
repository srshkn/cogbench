package services

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"strings"
	"sync"
	"time"

	"cogbench/internal/config"
	"cogbench/internal/generated/db"
	"cogbench/internal/monitoring"
	"cogbench/internal/prompt"
	"cogbench/internal/protocol"
	"cogbench/internal/provider/ollama"
)

type workers interface {
	Run(ctx context.Context, handler func(ctx context.Context) error) error
}

type repository interface {
	db.Querier
	Transaction(ctx context.Context, fn func(q *db.Queries) error) error
}

type provider interface {
	BaseURL() string
	ListModels(ctx context.Context) ([]ollama.Model, error)
	Request(ctx context.Context, model, prompt string, options config.OllamaConfig) (ollama.Result, error)
}

type promptHelper interface {
	Render(mode string, question *string, vars map[string]string) (string, error)
}

type Result struct {
	Number int
	Model  string
	Repeat int
	Prompt string
	Answer string
}

type service struct {
	promptHelper promptHelper
	client       provider
	repo         repository
	worker       workers
	openLog      func() (io.WriteCloser, error)
}

func NewEval(
	repo repository,
	client provider,
	ph promptHelper,
	workers workers,
	openLog func() (io.WriteCloser, error),
) (*service, error) {
	return &service{
		promptHelper: ph,
		client:       client,
		repo:         repo,
		worker:       workers,
		openLog:      openLog,
	}, nil
}

func (s *service) StartEval(
	ctx context.Context,
	configPath *string,
	onResult func(Result) error,
) (int, error) {

	logFile, err := s.openLog()
	if err != nil {
		return 0, fmt.Errorf("initialize monitoring: %w", err)
	}
	defer logFile.Close()
	logger := monitoring.New(logFile)
	cfg, err := config.New(configPath)
	if err != nil {
		return 0, fmt.Errorf("load eval config: %w", err)
	}

	if err := s.checkModels(ctx, cfg.Providers); err != nil {
		return 0, err
	}

	ids, err := s.createExperiments(ctx, cfg)
	if err != nil {
		return 0, fmt.Errorf("create experiments: %w", err)
	}

	total := 0
	var mu sync.Mutex
	onSaved := func(data db.GetJobExecutionDataRow, answer string) error {
		mu.Lock()
		defer mu.Unlock()
		total++
		if onResult == nil {
			return nil
		}
		if err := onResult(Result{
			Number: total,
			Model:  data.ModelName,
			Repeat: int(data.RepeatIndex) + 1,
			Prompt: data.Question,
			Answer: answer,
		}); err != nil {
			return fmt.Errorf("handle eval result: %w", err)
		}
		return nil
	}

	for _, id := range ids {

		if err := s.runExperiment(ctx, id, onSaved, logger); err != nil {
			return total, err
		}
	}

	return total, nil
}

func (s *service) runExperiment(
	ctx context.Context,
	id int64,
	onResult func(db.GetJobExecutionDataRow, string) error,
	logger *monitoring.Logger,
) (err error) {
	rows, err := s.repo.StartExperiment(ctx, id)
	if err != nil {
		return fmt.Errorf("start experiment %d: %w", id, err)
	}

	if rows != 1 {
		return fmt.Errorf("experiment %d cannot be started", id)
	}

	defer func() {
		if err == nil {
			return
		}
		cleanup, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer cancel()
		_, interruptErr := s.repo.InterruptExperiment(cleanup, id)
		err = errors.Join(err, interruptErr)
	}()

	if err := s.worker.Run(
		ctx,
		func(ctx context.Context) error {
			return s.work(ctx, id, onResult, logger)
		},
	); err != nil {
		return err
	}

	rows, err = s.repo.FinishExperiment(ctx, id)
	if err != nil {
		return fmt.Errorf("finish experiment %d: %w", id, err)
	}

	if rows != 1 {
		return fmt.Errorf("experiment %d still has unfinished jobs", id)
	}

	progress, err := s.repo.GetExperimentProgress(ctx, id)
	if err != nil {
		return fmt.Errorf("get experiment %d progress: %w", id, err)
	}

	if progress.Failed > 0 {
		return fmt.Errorf("experiment %d: %d jobs failed", id, progress.Failed)
	}

	return nil
}

type executionResult struct {
	raw     string
	parsed  string
	display string
}

func (s *service) execute(ctx context.Context, data db.GetJobExecutionDataRow, logger *monitoring.Logger) (executionResult, error, error) {
	if data.ProviderName != "ollama" {
		return executionResult{}, fmt.Errorf("unsupported provider: %q", data.ProviderName), nil
	}
	var options config.OllamaConfig
	var scenario protocol.Protocol
	var debate protocol.Debate
	var stages []config.Stage

	if data.Mode == "debate" {
		if err := json.Unmarshal([]byte(data.Variables), &debate); err != nil {
			return executionResult{}, fmt.Errorf("decode debate: %w", err), nil
		}
		scenario = debate
	} else {
		if err := json.Unmarshal([]byte(data.ModelConfig), &options); err != nil {
			return executionResult{}, fmt.Errorf("decode model options: %w", err), nil
		}
		// В variables у single хранится объект подстановок, у multistage — массив этапов.
		if strings.HasPrefix(data.Variables, "[") {
			if err := json.Unmarshal([]byte(data.Variables), &stages); err != nil {
				return executionResult{}, fmt.Errorf("decode multistage: %w", err), nil
			}
			if len(stages) == 0 {
				return executionResult{}, fmt.Errorf("empty multistage task"), nil
			}
			scenario = protocol.Multistage{
				Model:       data.ModelName,
				FirstPrompt: data.Question,
				Stages:      stages,
			}
		} else {
			scenario = protocol.Single{Model: data.ModelName, Prompt: data.Question}
		}
	}

	var history []protocol.Response
	for {
		request, err := scenario.Next(history)
		if err != nil {
			return executionResult{}, fmt.Errorf("next protocol request: %w", err), nil
		}
		if request == nil {
			break
		}
		if data.Mode == "debate" {
			options = debate.Participants[request.Role].Options
		}
		answer, requestErr, logErr := s.inference(ctx, data, request, options, logger)
		if requestErr != nil || logErr != nil {
			return executionResult{}, requestErr, logErr
		}
		response := protocol.Response{
			Model:   request.Model,
			Role:    request.Role,
			Variant: request.Variant,
			Prompt:  request.Prompt,
			Content: answer,
		}
		if stages != nil {
			response.Prompt = stages[len(history)].Prompt
		}
		if request.Role == "judge" {
			verdict := protocol.ParseVerdict(answer)
			response.Verdict = &verdict
		}
		history = append(history, response)
	}
	if data.Mode == "debate" {
		result := debateResult{
			ID:        debate.ID,
			Positions: debate.Positions,
			Swapped:   debate.Swapped,
			Turns:     history,
		}
		saved, err := result.encode()
		return saved, err, nil
	}
	answer := history[len(history)-1].Content
	result := executionResult{raw: answer, display: answer}
	if stages != nil {
		turns, err := json.Marshal(history)
		if err != nil {
			return executionResult{}, fmt.Errorf("encode multistage result: %w", err), nil
		}
		result.parsed = string(turns)
	}
	return result, nil, nil
}

func (s *service) inference(
	ctx context.Context,
	data db.GetJobExecutionDataRow,
	request *protocol.Request,
	options config.OllamaConfig,
	logger *monitoring.Logger,
) (string, error, error) {
	safeOptions := options
	safeOptions.System = nil
	event := map[string]any{
		"event":         "inference.started",
		"experiment_id": data.ExperimentID,
		"job_id":        data.JobID,
		"attempt":       data.AttemptCount,
		"model":         request.Model,
		"config":        safeOptions,
	}
	if err := logger.Write(event); err != nil {
		return "", nil, err
	}
	started := time.Now()
	result, requestErr := s.client.Request(ctx, request.Model, request.Prompt, options)
	event = map[string]any{
		"event":         "inference.completed",
		"experiment_id": data.ExperimentID,
		"job_id":        data.JobID,
		"attempt":       data.AttemptCount,
		"model":         request.Model,
		"duration_ms":   time.Since(started).Milliseconds(),
	}
	if result.StatusCode != 0 {
		event["http_status"] = result.StatusCode
	}
	if requestErr != nil {
		event["event"] = "inference.failed"
		category := "response"
		var netErr net.Error
		if errors.Is(requestErr, context.Canceled) {
			category = "cancelled"
		} else if errors.Is(requestErr, context.DeadlineExceeded) {
			category = "timeout"
		} else if errors.As(requestErr, &netErr) {
			category = "network"
		}
		event["error_category"] = category
	}
	if result.InputTokens != nil {
		event["input_tokens"] = *result.InputTokens
	}
	if result.OutputTokens != nil {
		event["output_tokens"] = *result.OutputTokens
	}
	if result.TotalDuration != nil {
		event["total_duration_ns"] = *result.TotalDuration
	}
	if result.LoadDuration != nil {
		event["load_duration_ns"] = *result.LoadDuration
	}
	if result.PromptEvalDuration != nil {
		event["prompt_eval_duration_ns"] = *result.PromptEvalDuration
	}
	if result.EvalDuration != nil {
		event["eval_duration_ns"] = *result.EvalDuration
	}
	if err := logger.Write(event); err != nil {
		return "", requestErr, err
	}
	return result.Response, requestErr, nil
}

// checkModels validates every configured model before the first inference request.
func (s *service) checkModels(ctx context.Context, providers []config.Provider) error {
	available, err := s.client.ListModels(ctx)
	if err != nil {
		return fmt.Errorf("list available Ollama models: %w", err)
	}

	names := make(map[string]struct{}, len(available))
	for _, model := range available {
		names[model.Model] = struct{}{}
	}

	for _, p := range providers {
		if p.Name != "ollama" {
			return fmt.Errorf("unsupported provider: %q", p.Name)
		}

		if len(p.Models) == 0 {
			return fmt.Errorf("provider %q has no models", p.Name)
		}

		for _, model := range p.Models {
			if _, ok := names[model.Name]; ok {
				continue
			}
			if strings.LastIndex(model.Name, ":") <= strings.LastIndex(model.Name, "/") {
				if _, ok := names[model.Name+":latest"]; ok {
					continue
				}
			}
			return fmt.Errorf("model %q is not available in Ollama at %s", model.Name, s.client.BaseURL())
		}
	}

	return nil
}

type variant struct {
	id        int64
	mode      string
	question  string
	variables string
}

func (s *service) variants(providers []config.Provider, e config.Experiment) ([]variant, error) {
	if e.Protocol == "debate" {
		return debateVariants(providers, e)
	}
	if e.Protocol == "multistage" {
		return multistageVariants(e)
	}
	var variants []variant
	for _, task := range e.Tasks {
		for _, question := range task.Questions {
			for _, v := range task.Vars {
				variables, err := json.Marshal(v)
				if err != nil {
					return nil, err
				}
				for _, mode := range e.Modes {
					text, err := s.promptHelper.Render(mode, &question.Template, v)
					if err != nil {
						return nil, err
					}
					variants = append(variants, variant{mode: mode, question: text, variables: string(variables)})
				}
			}
		}
	}
	return variants, nil
}

func multistageVariants(e config.Experiment) ([]variant, error) {
	var variants []variant
	for _, task := range e.Tasks {
		stages, err := json.Marshal(task.Stages)
		if err != nil {
			return nil, fmt.Errorf("encode stages: %w", err)
		}
		for _, mode := range e.Modes {
			first, err := prompt.WithMode(mode, task.Stages[0].Prompt)
			if err != nil {
				return nil, err
			}
			variants = append(variants, variant{
				mode:      mode,
				question:  first,
				variables: string(stages),
			})
		}
	}
	return variants, nil
}

func (s *service) createExperiments(
	ctx context.Context,
	cfg *config.Config,
) ([]int64, error) {
	snapshot, err := json.Marshal(cfg)
	if err != nil {
		return nil, err
	}

	var ids []int64
	err = s.repo.Transaction(ctx, func(q *db.Queries) error {

		for _, experiment := range cfg.Experiments {

			id, err := q.CreateExperiment(ctx, db.CreateExperimentParams{
				Name:           experiment.Name,
				SchemaVersion:  cfg.SсhemaVersion,
				EngineVersion:  "dev",
				RepeatCount:    int64(experiment.Repeat),
				ConfigSnapshot: string(snapshot),
			})
			if err != nil {
				return err
			}

			ids = append(ids, id)

			variants, err := s.variants(cfg.Providers, experiment)
			if err != nil {
				return fmt.Errorf("plan experiment %q: %w", experiment.Name, err)
			}
			for i, v := range variants {
				taskID, err := q.CreateTask(ctx, db.CreateTaskParams{
					ExperimentID: id,
					VariantIndex: int64(i),
					Question:     v.question,
					Variables:    v.variables,
				})
				if err != nil {
					return err
				}
				variants[i].id = taskID
			}

			for _, p := range cfg.Providers {
				providerID, err := q.CreateProvider(ctx, p.Name)
				if err != nil {
					return err
				}

				for _, model := range p.Models {
					modelID, err := q.CreateModel(ctx, db.CreateModelParams{
						Name:       model.Name,
						ProviderID: providerID,
					})
					if err != nil {
						return err
					}

					options, err := json.Marshal(model.Options)
					if err != nil {
						return err
					}
					experimentModelID, err := q.CreateExperimentModel(ctx, db.CreateExperimentModelParams{
						ExperimentID: id,
						ModelID:      modelID,
						Config:       string(options),
					})
					if err != nil {
						return err
					}

					// Спор привязан к судье, участники выбираются внутри протокола.
					if experiment.Protocol == "debate" && model.ID != experiment.Participants.Judge {
						continue
					}
					for _, v := range variants {
						for idx := 0; idx < experiment.Repeat; idx++ {
							err := q.CreateJob(ctx, db.CreateJobParams{
								ExperimentID:      id,
								TaskID:            v.id,
								ExperimentModelID: experimentModelID,
								Mode:              v.mode,
								RepeatIndex:       int64(idx),
							})
							if err != nil {
								return err
							}
						}
					}
				}
			}
		}
		return nil
	})

	if err != nil {
		return nil, err
	}

	return ids, nil
}

func (s *service) work(
	ctx context.Context,
	experimentID int64,
	onResult func(db.GetJobExecutionDataRow, string) error,
	logger *monitoring.Logger,
) error {
	for {
		if err := ctx.Err(); err != nil {
			return err
		}

		job, err := s.repo.ClaimJob(ctx, experimentID)
		if errors.Is(err, sql.ErrNoRows) {
			return nil
		}

		if err != nil {
			return fmt.Errorf("claim job: %w", err)
		}

		if err := s.runJob(ctx, job, onResult, logger); err != nil {
			return err
		}
	}
}

func (s *service) runJob(
	ctx context.Context,
	job db.Job,
	onResult func(db.GetJobExecutionDataRow, string) error,
	logger *monitoring.Logger,
) (err error) {
	// A cancelled context cannot be used to release a claimed job. Also release it
	// after storage failures so it can be recovered instead of remaining running.
	settled := false
	defer func() {
		if settled {
			return
		}

		cleanup, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer cancel()

		_, cleanupErr := s.repo.InterruptJob(cleanup, db.InterruptJobParams{
			JobID:        job.ID,
			AttemptCount: job.AttemptCount,
		})
		err = errors.Join(err, cleanupErr)
	}()

	data, executionErr := s.repo.GetJobExecutionData(ctx, job.ID)

	started := time.Now()

	var response executionResult
	if executionErr == nil {
		var logErr error
		response, executionErr, logErr = s.execute(ctx, data, logger)
		if logErr != nil {
			return fmt.Errorf("monitor inference: %w", logErr)
		}
	}

	if executionErr != nil {
		rows, err := s.repo.FailJob(ctx, db.FailJobParams{
			JobID:        job.ID,
			AttemptCount: job.AttemptCount,
			ErrorMessage: sql.NullString{
				String: executionErr.Error(),
				Valid:  true,
			},
		})
		if err != nil {
			return fmt.Errorf("fail job %d: %w", job.ID, err)
		}

		if rows != 1 {
			return fmt.Errorf("job %d is no longer owned by this worker", job.ID)
		}

		settled = true

		return nil
	}

	latency := time.Since(started).Milliseconds()

	err = s.repo.Transaction(ctx, func(q *db.Queries) error {
		rows, err := q.CompleteJob(ctx, db.CompleteJobParams{
			JobID:        job.ID,
			AttemptCount: job.AttemptCount,
		})
		if err != nil {
			return err
		}

		if rows != 1 {
			return fmt.Errorf("job %d is no longer owned by this worker", job.ID)
		}

		_, err = q.CreateJobResult(ctx, db.CreateJobResultParams{
			JobID:          job.ID,
			RawResponse:    response.raw,
			ParsedResponse: sql.NullString{String: response.parsed, Valid: response.parsed != ""},
			LatencyMs: sql.NullInt64{
				Int64: latency,
				Valid: true,
			},
		})

		return err
	})
	if err != nil {
		return fmt.Errorf("save job %d result: %w", job.ID, err)
	}

	settled = true
	if onResult != nil {
		return onResult(data, response.display)
	}

	return nil
}
