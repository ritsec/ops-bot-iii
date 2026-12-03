package data

import (
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/ritsec/ops-bot-iii/ent/signin"
	"github.com/ritsec/ops-bot-iii/ent/user"
)

func TestCreateIfAbsentForDateConcurrent(t *testing.T) {
	userID := uuid.NewString()
	if _, err := Client.User.Create().SetID(userID).Save(Ctx); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = Client.Signin.Delete().
			Where(signin.HasUserWith(user.IDEQ(userID))).
			Exec(Ctx)
		_ = Client.User.DeleteOneID(userID).Exec(Ctx)
	})

	const attempts = 8
	results := make(chan bool, attempts)
	errors := make(chan error, attempts)
	date := time.Date(2025, time.January, 1, 0, 0, 0, 0, time.UTC)

	var wg sync.WaitGroup
	for range attempts {
		wg.Add(1)
		go func() {
			defer wg.Done()
			created, err := Signin.CreateIfAbsentForDate(
				userID,
				signin.TypeGeneralMeeting,
				date,
				nil,
			)
			if err != nil {
				errors <- err
				return
			}
			results <- created
		}()
	}
	wg.Wait()
	close(results)
	close(errors)

	for err := range errors {
		t.Errorf("CreateIfAbsentForDate returned an error: %v", err)
	}

	createdCount := 0
	for created := range results {
		if created {
			createdCount++
		}
	}
	if createdCount != 1 {
		t.Errorf("CreateIfAbsentForDate created %d signins, want 1", createdCount)
	}
}
