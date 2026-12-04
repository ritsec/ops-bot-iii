package data

import (
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"sync"
	"time"

	"github.com/ritsec/ops-bot-iii/ent"
	"github.com/ritsec/ops-bot-iii/ent/signin"
	"github.com/ritsec/ops-bot-iii/ent/user"
	"github.com/ritsec/ops-bot-iii/structs"
	"gopkg.in/DataDog/dd-trace-go.v1/ddtrace"
	"gopkg.in/DataDog/dd-trace-go.v1/ddtrace/tracer"
)

// Signin is the interface for interacting with the signin table
type signin_s struct{}

var createIfAbsentForDateMu sync.Mutex

// Create creates a new signin for a user
func (*signin_s) Create(userID string, signinType signin.Type, ctx ddtrace.SpanContext) (*ent.Signin, error) {
	span := tracer.StartSpan(
		"data.signin:Create",
		tracer.ResourceName("Data.Signin.Create"),
		tracer.ChildOf(ctx),
	)
	defer span.Finish()

	entUser, err := User.Get(userID, span.Context())
	if err != nil {
		return nil, err
	}

	return Client.Signin.Create().
		SetUser(entUser).
		SetType(signinType).
		Save(Ctx)
}

// GetSignins gets all signins for a user
func (*signin_s) GetSignins(id string, ctx ddtrace.SpanContext) (int, error) {
	span := tracer.StartSpan(
		"data.signin:GetSignins",
		tracer.ResourceName("Data.Signin.GetSignins"),
		tracer.ChildOf(ctx),
	)
	defer span.Finish()

	return Client.Signin.Query().
		Where(signin.HasUserWith(user.IDEQ(id))).
		Count(Ctx)
}

// GetSigninsSince gets the number of signins for a user made at or after since
func (*signin_s) GetSigninsSince(id string, since time.Time, ctx ddtrace.SpanContext) (int, error) {
	span := tracer.StartSpan(
		"data.signin:GetSigninsSince",
		tracer.ResourceName("Data.Signin.GetSigninsSince"),
		tracer.ChildOf(ctx),
	)
	defer span.Finish()

	return Client.Signin.Query().
		Where(
			signin.HasUserWith(user.IDEQ(id)),
			signin.TimestampGTE(since),
		).
		Count(Ctx)
}

// GetSigninsByType gets all signins for a user of a specific type
func (*signin_s) GetSigninsByType(id string, signinType signin.Type, ctx ddtrace.SpanContext) (int, error) {
	span := tracer.StartSpan(
		"data.signin:GetSigninsByType",
		tracer.ResourceName("Data.Signin.GetSigninsByType"),
		tracer.ChildOf(ctx),
	)
	defer span.Finish()

	return Client.Signin.Query().
		Where(
			signin.HasUserWith(user.IDEQ(id)),
			signin.TypeEQ(signinType),
		).
		Count(Ctx)
}

// RecentSignin checks if a user has signed in recently
func (*signin_s) RecentSignin(userID string, signinType signin.Type, ctx ddtrace.SpanContext) (bool, error) {
	span := tracer.StartSpan(
		"data.signin:RecentSignin",
		tracer.ResourceName("Data.Signin.RecentSignin"),
		tracer.ChildOf(ctx),
	)
	defer span.Finish()

	ok, err := Client.Signin.Query().
		Where(
			signin.HasUserWith(user.IDEQ(userID)),
			signin.TypeEQ(signinType),
			signin.TimestampGTE(time.Now().Add(-12*time.Hour)),
		).
		Exist(Ctx)
	if err != nil {
		return false, err
	}
	return ok, nil
}

func (*signin_s) Query(delta time.Duration, signinType signin.Type, ctx ddtrace.SpanContext) (structs.PairList[string], error) {
	span := tracer.StartSpan(
		"data.signin:Query",
		tracer.ResourceName("Data.Signin.Query"),
		tracer.ChildOf(ctx),
	)
	defer span.Finish()

	var (
		entSignins []*ent.Signin
		err        error
	)

	switch signinType {
	case "All": 
		entSignins, err = Client.Signin.Query().
			Where(
				signin.TimestampGTE(time.Now().Add(-delta)),
			).
			WithUser().
			All(Ctx)
	default:
		entSignins, err = Client.Signin.Query().
			Where(
				signin.TypeEQ(signinType),
				signin.TimestampGTE(time.Now().Add(-delta)),
			).
			WithUser().
			All(Ctx)
	}
	if err != nil {
		return nil, err
	}

	userCount := make(map[string]int)

	for _, entSignin := range entSignins {
		userCount[entSignin.Edges.User.ID]++
	}

	pairList := make(structs.PairList[string], len(userCount))

	i := 0
	for userID, count := range userCount {
		pairList[i] = structs.Pair[string]{Key: userID, Value: count}
		i++
	}

	pairList.Sort()
	pairList.Reverse()

	return pairList, nil
}

func (s *signin_s) DQuery(date time.Time, signinType signin.Type, ctx ddtrace.SpanContext) (structs.PairList[string], error) {
	span := tracer.StartSpan(
		"data.signin:Query",
		tracer.ResourceName("Data.Signin.Query"),
		tracer.ChildOf(ctx),
	)
	defer span.Finish()

	var (
		entSignins []*ent.Signin
		err        error
	)

	// Calculate start and end of the specified date
	// Make the time 00:00:00
	startOfDay := date.Truncate(24 * time.Hour)
	// Set end time to end of the day 11:59:59
	endOfDay := startOfDay.Add(24 * time.Hour).Add(-time.Second)

	switch signinType {
	case "All":
		entSignins, err = Client.Signin.Query().
			Where(
				signin.TimestampGTE(startOfDay),
				signin.TimestampLTE(endOfDay),
			).
			WithUser().
			All(Ctx)
	default:
		entSignins, err = Client.Signin.Query().
			Where(
				signin.TypeEQ(signinType),
				signin.TimestampGTE(startOfDay),
				signin.TimestampLTE(endOfDay),
			).
			WithUser().
			All(Ctx)
	}
	if err != nil {
		return nil, err
	}

	userCount := make(map[string]int)

	for _, entSignin := range entSignins {
		userCount[entSignin.Edges.User.ID]++
	}

	pairList := make(structs.PairList[string], len(userCount))

	i := 0
	for userID, count := range userCount {
		pairList[i] = structs.Pair[string]{Key: userID, Value: count}
		i++
	}

	pairList.Sort()
	pairList.Reverse()

	return pairList, nil
}

// ListByTypeSince lists signins of signinType (or all types when signinType is "All") with timestamps at or after since, sorted ascending by timestamp. The returned slice is capped at 50 rows (bounded before the user join so only the bounded set loads user objects); the second return value is the exact total number of matching signins, counted with a separate query that has no user join, so callers can report honest totals when the slice is truncated.
func (*signin_s) ListByTypeSince(since time.Time, signinType signin.Type, ctx ddtrace.SpanContext) ([]*ent.Signin, int, error) {
	span := tracer.StartSpan(
		"data.signin:ListByTypeSince",
		tracer.ResourceName("Data.Signin.ListByTypeSince"),
		tracer.ChildOf(ctx),
	)
	defer span.Finish()

	var (
		entSignins []*ent.Signin
		err        error
	)

	if signinType == "All" {
		entSignins, err = Client.Signin.Query().
			Where(
				signin.TimestampGTE(since),
			).
			Order(ent.Asc(signin.FieldTimestamp)).
			Limit(50).
			WithUser().
			All(Ctx)
	} else {
		entSignins, err = Client.Signin.Query().
			Where(
				signin.TypeEQ(signinType),
				signin.TimestampGTE(since),
			).
			Order(ent.Asc(signin.FieldTimestamp)).
			Limit(50).
			WithUser().
			All(Ctx)
	}
	if err != nil {
		return nil, 0, err
	}

	slices.SortStableFunc(entSignins, func(a, b *ent.Signin) int {
		return a.Timestamp.Compare(b.Timestamp)
	})

	var total int
	if signinType == "All" {
		total, err = Client.Signin.Query().
			Where(
				signin.TimestampGTE(since),
			).
			Count(Ctx)
	} else {
		total, err = Client.Signin.Query().
			Where(
				signin.TypeEQ(signinType),
				signin.TimestampGTE(since),
			).
			Count(Ctx)
	}
	if err != nil {
		return nil, 0, err
	}

	return entSignins, total, nil
}

// HasSigninOnDate reports whether userID has at least one signin of signinType whose timestamp falls on the same calendar day (UTC) as date. The day boundaries MUST be identical to DQuery's (read it first and mirror exactly).
func (*signin_s) HasSigninOnDate(userID string, signinType signin.Type, date time.Time, ctx ddtrace.SpanContext) (bool, error) {
	span := tracer.StartSpan(
		"data.signin:HasSigninOnDate",
		tracer.ResourceName("Data.Signin.HasSigninOnDate"),
		tracer.ChildOf(ctx),
	)
	defer span.Finish()

	startOfDay := date.Truncate(24 * time.Hour)
	endOfDay := startOfDay.Add(24 * time.Hour).Add(-time.Second)

	exists, err := Client.Signin.Query().
		Where(
			signin.HasUserWith(user.IDEQ(userID)),
			signin.TypeEQ(signinType),
			signin.TimestampGTE(startOfDay),
			signin.TimestampLTE(endOfDay),
		).
		Exist(Ctx)
	if err != nil {
		return false, err
	}

	return exists, nil
}

// CreateWithTimestamp creates a signin for userID of signinType with an explicit timestamp (used by the retroactive import command).
func (*signin_s) CreateWithTimestamp(userID string, signinType signin.Type, timestamp time.Time, ctx ddtrace.SpanContext) (*ent.Signin, error) {
	span := tracer.StartSpan(
		"data.signin:CreateWithTimestamp",
		tracer.ResourceName("Data.Signin.CreateWithTimestamp"),
		tracer.ChildOf(ctx),
	)
	defer span.Finish()

	entUser, err := User.Get(userID, span.Context())
	if err != nil {
		return nil, err
	}

	return Client.Signin.Create().
		SetUser(entUser).
		SetType(signinType).
		SetTimestamp(timestamp).
		Save(Ctx)
}

// CreateIfAbsentForDate atomically checks whether userID already has a signin of
// signinType on the calendar day (UTC) of date and, if not, creates one with the
// midnight-UTC timestamp for that day. It returns true when a signin was created
// and false when one already existed. The check and insert run inside a single
// transaction so concurrent imports cannot both pass the check.
func (*signin_s) CreateIfAbsentForDate(userID string, signinType signin.Type, date time.Time, ctx ddtrace.SpanContext) (bool, error) {
	createIfAbsentForDateMu.Lock()
	defer createIfAbsentForDateMu.Unlock()

	span := tracer.StartSpan(
		"data.signin:CreateIfAbsentForDate",
		tracer.ResourceName("Data.Signin.CreateIfAbsentForDate"),
		tracer.ChildOf(ctx),
	)
	defer span.Finish()

	tx, err := Client.Tx(Ctx)
	if err != nil {
		return false, err
	}
	defer func() {
	    if err := tx.Rollback(); err != nil && !errors.Is(err, sql.ErrTxDone) {
		_ = fmt.Errorf("rollback tx failed: %v", err)
	    }
	}()

	timestamp := date.Truncate(24 * time.Hour)
	endOfDay := timestamp.Add(24 * time.Hour).Add(-time.Second)

	exists, err := tx.Signin.Query().
		Where(
			signin.HasUserWith(user.IDEQ(userID)),
			signin.TypeEQ(signinType),
			signin.TimestampGTE(timestamp),
			signin.TimestampLTE(endOfDay),
		).
		Exist(Ctx)
	if err != nil {
		return false, err
	}
	if exists {
		return false, nil
	}

	entUser, err := tx.User.Get(Ctx, userID)
	if err != nil {
		return false, err
	}

	if _, err := tx.Signin.Create().
		SetUser(entUser).
		SetType(signinType).
		SetTimestamp(timestamp).
		Save(Ctx); err != nil {
		return false, err
	}

	return true, tx.Commit()
}
