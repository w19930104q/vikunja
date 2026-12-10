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

package websocket

import (
	"testing"

	"code.vikunja.io/api/pkg/events"
	"code.vikunja.io/api/pkg/models"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestBucketUpdatedListenerPublishesToSubscribers(t *testing.T) {
	assert.True(t, isValidEvent((&models.BucketUpdatedEvent{}).Name()))

	InitHub()
	conn := &Connection{
		userID:        1,
		authenticated: true,
		subscriptions: map[string]bool{
			(&models.BucketUpdatedEvent{}).Name(): true,
		},
		send: make(chan OutgoingMessage, 16),
	}
	GetHub().Register(conn)

	event := &models.BucketUpdatedEvent{
		ProjectID: 1,
		ViewID:    4,
		Bucket: &models.Bucket{
			ID:       2,
			WIPLimit: 3,
			WIPCount: 1,
		},
	}
	events.TestListener(t, event, &BucketUpdatedListener{})

	require.Len(t, conn.send, 1)
	msg := <-conn.send
	assert.Equal(t, (&models.BucketUpdatedEvent{}).Name(), msg.Event)
	pushed, ok := msg.Data.(models.BucketUpdatedEvent)
	require.True(t, ok)
	assert.Equal(t, int64(1), pushed.ProjectID)
	require.NotNil(t, pushed.Bucket)
	assert.Equal(t, int64(2), pushed.Bucket.ID)
	assert.Equal(t, int64(3), pushed.Bucket.WIPLimit)
}
