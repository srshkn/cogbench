package services

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"cogbench/internal/config"
	"cogbench/internal/generated/db"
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
	Request(ctx context.Context, model, prompt string, options config.OllamaConfig) (string, error)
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
}

func NewEval(
	repo repository,
	client provider,
	ph promptHelper,
	workers workers,
) (*service, error) {
	return &service{
		promptHelper: ph,
		client:       client,
		repo:         repo,
		worker:       workers,
	}, nil
}

func (s *service) StartEval(
	ctx context.Context,
	configPath *string,
	onResult func(Result) error,
) (int, error) {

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

		if err := s.runExperiment(ctx, id, onSaved); err != nil {
			return total, err
		}
	}

	return total, nil
}

func (s *service) runExperiment(
	ctx context.Context,
	id int64,
	onResult func(db.GetJobExecutionDataRow, string) error,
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
			return s.work(ctx, id, onResult)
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

func (s *service) execute(ctx context.Context, data db.GetJobExecutionDataRow) (string, error) {
	if data.ProviderName != "ollama" {
		return "", fmt.Errorf("unsupported provider: %q", data.ProviderName)
	}

	var options config.OllamaConfig
	if err := json.Unmarshal([]byte(data.ModelConfig), &options); err != nil {
		return "", fmt.Errorf("decode model options: %w", err)
	}

	return s.client.Request(
		ctx,
		data.ModelName,
		data.Question,
		options,
	)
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

			// A rendered variant is shared by all experiment models and repetitions.
			type variant struct {
				id   int64
				mode string
			}

			var variants []variant
			for _, task := range experiment.Tasks {
				for _, question := range task.Questions {
					for _, v := range task.Vars {
						for _, mode := range experiment.Modes {
							text, err := s.promptHelper.Render(mode, &question.Template, v)
							if err != nil {
								return err
							}

							variables, err := json.Marshal(v)
							if err != nil {
								return err
							}

							taskID, err := q.CreateTask(ctx, db.CreateTaskParams{
								ExperimentID: id,
								VariantIndex: int64(len(variants)),
								Question:     text,
								Variables:    string(variables),
							})
							if err != nil {
								return err
							}

							variants = append(variants, variant{
								id:   taskID,
								mode: mode,
							})
						}
					}
				}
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

		if err := s.runJob(ctx, job, onResult); err != nil {
			return err
		}
	}
}

func (s *service) runJob(
	ctx context.Context,
	job db.Job,
	onResult func(db.GetJobExecutionDataRow, string) error,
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

	var response string
	if executionErr == nil {
		response, executionErr = s.execute(ctx, data)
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
			JobID:       job.ID,
			RawResponse: response,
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
		return onResult(data, response)
	}

	return nil
}
