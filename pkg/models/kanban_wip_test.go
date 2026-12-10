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
	"sync"
	"testing"

	"code.vikunja.io/api/pkg/db"
	"code.vikunja.io/api/pkg/user"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestBucketWIPLimitAndExemption(t *testing.T) {
	u := &user.User{ID: 1}

	t.Run("exemption frees effective capacity and revoking restores it", func(t *testing.T) {
		db.LoadAndAssertFixtures(t)
		s := db.NewSession()
		defer s.Close()

		bucket := &Bucket{
			Title:         "WIP doing",
			ProjectViewID: 4,
			CreatedByID:   1,
			WIPLimit:      1,
		}
		require.NoError(t, bucket.Create(s, u))

		move := func(taskID int64) error {
			tb := &TaskBucket{
				TaskID:        taskID,
				BucketID:      bucket.ID,
				ProjectViewID: 4,
				ProjectID:     1,
			}
			return tb.Update(s, u)
		}

		require.NoError(t, move(9))
		err := move(10)
		require.Error(t, err)
		assert.True(t, IsErrBucketWIPLimitExceeded(err))

		exempted, err := SetBucketWIPExemption(s, u, 1, 4, bucket.ID, 9, true)
		require.NoError(t, err)
		assert.Equal(t, int64(0), exempted.WIPCount)
		assert.ElementsMatch(t, []int64{9}, exempted.WIPExemptTaskIDs)

		require.NoError(t, move(10))

		err = move(11)
		require.Error(t, err)
		assert.True(t, IsErrBucketWIPLimitExceeded(err))

		revoked, err := SetBucketWIPExemption(s, u, 1, 4, bucket.ID, 9, false)
		require.NoError(t, err)
		assert.Equal(t, int64(2), revoked.WIPCount)
		assert.Empty(t, revoked.WIPExemptTaskIDs)

		require.NoError(t, s.Commit())

		db.AssertExists(t, "task_buckets", map[string]interface{}{
			"task_id":         9,
			"project_view_id": 4,
			"bucket_id":       bucket.ID,
			"wip_exempt":      false,
		}, false)
		db.AssertExists(t, "task_buckets", map[string]interface{}{
			"task_id":         10,
			"project_view_id": 4,
			"bucket_id":       bucket.ID,
		}, false)
	})

	t.Run("only project admins can grant exemptions", func(t *testing.T) {
		db.LoadAndAssertFixtures(t)
		s := db.NewSession()
		defer s.Close()

		bucket := &Bucket{
			Title:         "admin exemption",
			ProjectViewID: 4,
			CreatedByID:   1,
			WIPLimit:      1,
		}
		require.NoError(t, bucket.Create(s, u))
		require.NoError(t, s.Commit())

		foreign := db.NewSession()
		defer foreign.Close()
		_, err := SetBucketWIPExemption(
			foreign,
			&user.User{ID: 15},
			1,
			4,
			bucket.ID,
			9,
			true,
		)
		require.Error(t, err)
		assert.True(t, IsErrGenericForbidden(err))

		// User 1 has write access to project 10 through users_projects, but not admin.
		writeSession := db.NewSession()
		defer writeSession.Close()
		_, err = SetBucketWIPExemption(writeSession, u, 10, 40, 10, 19, true)
		require.Error(t, err)
		assert.True(t, IsErrGenericForbidden(err))
	})
}

func TestBucketWIPLimitConcurrentMoves(t *testing.T) {
	db.LoadAndAssertFixtures(t)
	setup := db.NewSession()
	defer setup.Close()

	bucket := &Bucket{
		Title:         "concurrent WIP",
		ProjectViewID: 4,
		CreatedByID:   1,
		WIPLimit:      1,
	}
	require.NoError(t, bucket.Create(setup, &user.User{ID: 1}))
	require.NoError(t, setup.Commit())

	start := make(chan struct{})
	var wg sync.WaitGroup
	results := make(chan error, 2)

	for _, taskID := range []int64{1, 3} {
		wg.Add(1)
		go func(taskID int64) {
			defer wg.Done()
			s := db.NewSession()
			defer s.Close()

			<-start
			tb := &TaskBucket{
				TaskID:        taskID,
				BucketID:      bucket.ID,
				ProjectViewID: 4,
				ProjectID:     1,
			}
			if err := tb.Update(s, &user.User{ID: 1}); err != nil {
				_ = s.Rollback()
				results <- err
				return
			}
			if err := s.Commit(); err != nil {
				_ = s.Rollback()
				results <- err
				return
			}
			results <- nil
		}(taskID)
	}

	close(start)
	wg.Wait()
	close(results)

	var succeeded, rejected int
	for err := range results {
		if err == nil {
			succeeded++
			continue
		}
		rejected++
		assert.True(t, IsErrBucketWIPLimitExceeded(err), "expected WIP rejection, got %v", err)
	}
	assert.Equal(t, 1, succeeded)
	assert.Equal(t, 1, rejected)

	verify := db.NewSession()
	defer verify.Close()
	count, err := verify.Where("bucket_id = ?", bucket.ID).Count(&TaskBucket{})
	require.NoError(t, err)
	assert.Equal(t, int64(1), count)
}
