package cli

import (
	"context"
	"database/sql"
	"encoding/csv"
	"fmt"
	"os"
	"strconv"

	db "cogbench/internal/generated/db"
	"github.com/spf13/cobra"
)

type exportRepository interface {
	ListExperimentExport(context.Context) ([]db.ListExperimentExportRow, error)
}

func newExportCmd(repo exportRepository) *cobra.Command {
	return &cobra.Command{
		Use:   "export",
		Short: "Export all experiments to experiments.csv",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			count, err := exportExperiments(cmd.Context(), repo, "experiments.csv")
			if err != nil {
				return err
			}
			_, err = fmt.Fprintf(cmd.OutOrStdout(), "Exported %d experiments to experiments.csv\n", count)
			return err
		},
	}
}

func exportExperiments(ctx context.Context, repo exportRepository, path string) (count int, err error) {
	rows, err := repo.ListExperimentExport(ctx)
	if err != nil {
		return 0, fmt.Errorf("load experiments for export: %w", err)
	}
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return 0, fmt.Errorf("create export file %s: %w", path, err)
	}
	defer func() {
		if closeErr := file.Close(); err == nil && closeErr != nil {
			err = fmt.Errorf("close export file: %w", closeErr)
		}
		if err != nil {
			if removeErr := os.Remove(path); removeErr != nil {
				err = fmt.Errorf("%w; remove incomplete export: %v", err, removeErr)
			}
		}
	}()

	writer := csv.NewWriter(file)
	header := []string{
		"experiment_id", "experiment", "experiment_created_at", "provider", "model", "model_family",
		"model_digest", "model_config", "task_id", "variant_index", "question", "variables", "expected_answer",
		"job_id", "mode", "repeat_index", "status", "attempt_count", "error_message", "raw_response",
		"parsed_response", "latency_ms", "input_tokens", "output_tokens", "is_correct", "score",
	}
	if err = writer.Write(header); err != nil {
		return 0, fmt.Errorf("write CSV header: %w", err)
	}
	var lastID int64
	for i, row := range rows {
		if err = ctx.Err(); err != nil {
			return 0, fmt.Errorf("export experiments: %w", err)
		}
		if i == 0 || row.ExperimentID != lastID {
			count++
			lastID = row.ExperimentID
		}
		record := []string{
			strconv.FormatInt(row.ExperimentID, 10), row.Experiment, row.ExperimentCreatedAt,
			row.Provider.String, row.Model.String, row.ModelFamily.String, row.ModelDigest.String, row.ModelConfig.String,
			nullableInt(row.TaskID), nullableInt(row.VariantIndex), row.Question.String, row.Variables.String, row.ExpectedAnswer.String,
			nullableInt(row.JobID), row.Mode.String, nullableInt(row.RepeatIndex), row.Status.String, nullableInt(row.AttemptCount),
			row.ErrorMessage.String, row.RawResponse.String, row.ParsedResponse.String, nullableInt(row.LatencyMs),
			nullableInt(row.InputTokens), nullableInt(row.OutputTokens), nullableInt(row.IsCorrect), nullableFloat(row.Score),
		}
		if err = writer.Write(record); err != nil {
			return 0, fmt.Errorf("write CSV row: %w", err)
		}
	}
	writer.Flush()
	if err = writer.Error(); err != nil {
		return 0, fmt.Errorf("flush CSV: %w", err)
	}
	if err = ctx.Err(); err != nil {
		return 0, fmt.Errorf("export experiments: %w", err)
	}
	return count, nil
}

func nullableInt(value sql.NullInt64) string {
	if !value.Valid {
		return ""
	}
	return strconv.FormatInt(value.Int64, 10)
}

func nullableFloat(value sql.NullFloat64) string {
	if !value.Valid {
		return ""
	}
	return strconv.FormatFloat(value.Float64, 'g', -1, 64)
}
