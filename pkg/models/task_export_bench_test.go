// Vikunja is a to-do list application to facilitate your life.
// Copyright 2018-present Vikunja and contributors. All rights reserved.
//
// This program is free software: you can redistribute it and/or modify
// it under the terms of the GNU Affero General Public License as published by
// the Free Software Foundation, either version 3 of the License, or
// (at your option) any later version.
//
// This program is distributed in the hope that it will be useful,
// but WITHOUT ANY WARRANTY; without even the implied warranty of
// MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE.  See the
// GNU Affero General Public License for more details.
//
// You should have received a copy of the GNU Affero General Public License
// along with this program.  If not, see <https://www.gnu.org/licenses/>.

package models

import (
	"context"
	"fmt"
	"io"
	"strings"
	"testing"
	"time"

	"code.vikunja.io/api/pkg/db"
	"code.vikunja.io/api/pkg/user"

	"github.com/stretchr/testify/require"
)

// BenchmarkTaskExport10kCSV exercises the streaming exporter at the audit
// scale in the requirement. Run with:
//
//	go test -tags osusergo ./pkg/models -run '^$' -bench BenchmarkTaskExport10kCSV -benchtime=1x
func benchmarkTaskExport10k(b *testing.B, format TaskExportFormat) {
	const taskCount = 10_000

	setupSession := db.NewSession()
	defer setupSession.Close()

	project := &Project{
		Title:      "Benchmark task export 10k",
		Identifier: "B10K",
		OwnerID:    1,
	}
	insertTestProject(b, setupSession, project)

	description := strings.Repeat("audit description content ", 40)
	tasks := make([]*Task, 0, taskCount)
	now := time.Now().UTC()
	for i := 1; i <= taskCount; i++ {
		due := now.Add(time.Duration(i) * time.Minute)
		tasks = append(tasks, &Task{
			Title:       fmt.Sprintf("Benchmark task %05d with a longer title for CSV output", i),
			Description: description + fmt.Sprintf(" Task %d.", i),
			ProjectID:   project.ID,
			CreatedByID: 1,
			Index:       int64(i),
			PercentDone: float64(i%100) / 100,
			Done:        i%7 == 0,
			DueDate:     due,
			Created:     now.Add(-time.Duration(taskCount-i) * time.Second),
			Updated:     now,
		})
	}
	for start := 0; start < len(tasks); start += 200 {
		end := min(start+200, len(tasks))
		if _, err := setupSession.Insert(tasks[start:end]); err != nil {
			b.Fatalf("insert tasks batch %d: %v", start, err)
		}
	}

	label := &Label{Title: "Benchmark label", CreatedByID: 1}
	if _, err := setupSession.Insert(label); err != nil {
		b.Fatalf("insert label: %v", err)
	}
	labelTasks := make([]*LabelTask, 0, taskCount)
	for _, task := range tasks {
		labelTasks = append(labelTasks, &LabelTask{TaskID: task.ID, LabelID: label.ID})
	}
	for start := 0; start < len(labelTasks); start += 500 {
		end := min(start+500, len(labelTasks))
		if _, err := setupSession.Insert(labelTasks[start:end]); err != nil {
			b.Fatalf("insert label tasks batch %d: %v", start, err)
		}
	}
	require.NoError(b, setupSession.Commit())

	auth := &user.User{ID: 1}
	b.ReportAllocs()
	b.ResetTimer()

	for range b.N {
		exporter, err := NewTaskExportStream(context.Background(), auth, TaskExportFilter{
			ProjectIDs: []int64{project.ID},
		})
		require.NoError(b, err)

		count, err := exporter.WriteTo(io.Discard, format)
		require.NoError(b, err)
		require.Equal(b, taskCount, count)
		require.NoError(b, exporter.Close())
	}
}

func BenchmarkTaskExport10kCSV(b *testing.B) {
	benchmarkTaskExport10k(b, TaskExportFormatCSV)
}

func BenchmarkTaskExport10kJSON(b *testing.B) {
	benchmarkTaskExport10k(b, TaskExportFormatJSON)
}
