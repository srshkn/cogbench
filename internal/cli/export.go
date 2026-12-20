package cli

import (
	"context"
	"database/sql"
	"encoding/csv"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	db "cogbench/internal/generated/db"

	"github.com/spf13/cobra"
)

const (
	nameFileCSV string = "experiments.csv"
)

type exportRepository interface {
	ListExperimentExport(context.Context) ([]db.ListExperimentExportRow, error)
}

func newExportCmd(repo exportRepository) *cobra.Command {
	var name string
	cmd := &cobra.Command{
		Use:   "export",
		Short: "Export all experiments to a CSV file",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			count, path, err := exportExperiments(
				cmd.Context(),
				repo,
				name,
			)
			if err != nil {
				return err
			}

			_, err = fmt.Fprintf(
				cmd.OutOrStdout(),
				"Exported %d experiments to %s\n",
				count,
				path,
			)

			return err
		},
	}

	cmd.Flags().StringVarP(
		&name,
		"name",
		"n",
		nameFileCSV,
		"Export file name (supported extension: .csv)",
	)

	return cmd
}

func exportExperiments(ctx context.Context, repo exportRepository, path string) (count int, actualPath string, err error) {
	if filepath.Ext(path) != ".csv" {
		return 0, "", fmt.Errorf(
			"specify a supported file extension: .csv (unsupported or missing extension in %q)",
			path,
		)
	}

	rows, err := repo.ListExperimentExport(ctx)
	if err != nil {
		return 0, "", fmt.Errorf(
			"load experiments for export: %w",
			err,
		)
	}

	base := strings.TrimSuffix(path, ".csv")

	actualPath = path

	var file *os.File

	for i := 1; ; i++ {
		file, err = os.OpenFile(actualPath, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
		if !os.IsExist(err) {
			break
		}
		actualPath = fmt.Sprintf("%s_%d.csv", base, i)
	}
	if err != nil {
		return 0, "", fmt.Errorf("create export file %s: %w", actualPath, err)
	}
	defer func() {
		if closeErr := file.Close(); err == nil && closeErr != nil {
			err = fmt.Errorf("close export file: %w", closeErr)
		}
		if err != nil {
			if removeErr := os.Remove(actualPath); removeErr != nil {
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
		return 0, actualPath, fmt.Errorf("write CSV header: %w", err)
	}

	var lastID int64

	for i, row := range rows {
		if err = ctx.Err(); err != nil {
			return 0, actualPath, fmt.Errorf("export experiments: %w", err)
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
			return 0, actualPath, fmt.Errorf("write CSV row: %w", err)
		}
	}

	writer.Flush()

	if err = writer.Error(); err != nil {
		return 0, actualPath, fmt.Errorf("flush CSV: %w", err)
	}

	if err = ctx.Err(); err != nil {
		return 0, actualPath, fmt.Errorf("export experiments: %w", err)
	}

	return count, actualPath, nil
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
