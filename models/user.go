package models

import (
	"context"
	"time"

	"github.com/go-pg/pg/v10"
	"github.com/pkg/errors"

	uuid "github.com/satori/go.uuid"
)

type User struct {
	tableName struct{}  `pg:"user"`
	UserID    uuid.UUID `pg:"user_id,pk"`
	// Email is identity, in both deployments -- never a contact preference.
	// On webtor.io it is what services/claims keys the tier lookup on and
	// what GetOrCreateUser matches Patreon accounts by. In self-hosted it is
	// the literal string "admin", and services/adminauth plus
	// services/auth.registerAdminUser look up that row by
	// `email = 'admin'` on every single request (there is no session-
	// carried user id in that path). Changing Email out from under either
	// mechanism breaks it silently.
	Email string
	// Password holds the argon2id hash of the self-hosted administrator's
	// password (services/adminauth). It is empty for every other user and on
	// every SuperTokens-backed deployment.
	Password      string
	PatreonUserID *string `pg:"patreon_user_id"`
	CreatedAt     time.Time
	UpdatedAt     time.Time
	Tier          string
}

// GetOrCreateUser finds or creates a user.
// If patreonID is provided (non-nil), it first looks up by patreon_member_id.
// - If found, it updates the email if different and returns the user.
// If not found (or patreonID is nil), it falls back to lookup by email.
// - If an email user is found and patreonID is provided but missing on the record, it links it.
// - Otherwise, it creates a new user with provided email (and patreonID if given).
func GetOrCreateUser(ctx context.Context, db *pg.DB, email string, patreonUserID *string) (*User, bool, error) {
	user := &User{}

	// 1) If patreonUserID provided, try to find by patreon_member_id
	if patreonUserID != nil {
		err := db.Model(user).
			Context(ctx).
			Where("patreon_user_id = ?", patreonUserID).
			Limit(1).
			Select()
		if err == nil {
			// Update email if it differs. When the new Patreon address
			// already names another account, keep the old one: failing here
			// fails every request of the session and locks the patron out of
			// the paid account.
			if user.Email != email && email != "" {
				prev := user.Email
				user.Email = email
				_, uerr := db.Model(user).
					Context(ctx).
					Column("email").
					WherePK().
					Update()
				if isUniqueViolation(uerr) {
					user.Email = prev
				} else if uerr != nil {
					return nil, false, uerr
				}
			}
			return user, false, nil
		}
		if !errors.Is(err, pg.ErrNoRows) {
			return nil, false, err
		}
	}

	// 2) Fallback: find by email
	err := db.Model(user).
		Context(ctx).
		Where("email = ?", email).
		Limit(1).
		Select()
	if err == nil {
		// Link patreonUserID if provided and not already set
		if patreonUserID != nil && (user.PatreonUserID == nil || *user.PatreonUserID != *patreonUserID) {
			user.PatreonUserID = patreonUserID
			if _, uerr := db.Model(user).
				Context(ctx).
				Column("patreon_user_id").
				WherePK().
				Update(); uerr != nil {
				return nil, false, uerr
			}
		}
		return user, false, nil
	}
	if !errors.Is(err, pg.ErrNoRows) {
		return nil, false, err // DB error
	}

	// 3) Create new user. Right after sign-in the browser sends two requests
	// with the fresh session at once, both miss step 2 and both get here; the
	// loser hits user_email_key and must take the winner's row via step 2.
	user.Email = email
	user.PatreonUserID = patreonUserID
	_, err = db.Model(user).
		Context(ctx).
		Insert()
	if isUniqueViolation(err) {
		return GetOrCreateUser(ctx, db, email, patreonUserID)
	}
	if err != nil {
		return nil, false, err
	}
	return user, true, nil
}

func isUniqueViolation(err error) bool {
	var pgErr pg.Error
	return errors.As(err, &pgErr) && pgErr.Field('C') == "23505"
}

// GetUserByID loads a user record by primary key. Returns (nil, nil) when no
// row is found so callers can distinguish "missing" from a DB error.
func GetUserByID(ctx context.Context, db *pg.DB, userID uuid.UUID) (*User, error) {
	u := &User{}
	err := db.Model(u).
		Context(ctx).
		Where("user_id = ?", userID).
		Limit(1).
		Select()
	if err != nil {
		if errors.Is(err, pg.ErrNoRows) {
			return nil, nil
		}
		return nil, errors.Wrap(err, "failed to load user by id")
	}
	return u, nil
}

func DeleteUser(ctx context.Context, db *pg.DB, userID uuid.UUID) error {
	_, err := db.Model((*User)(nil)).
		Context(ctx).
		Where("user_id = ?", userID).
		Delete()
	if err != nil {
		return errors.Wrap(err, "failed to delete user")
	}
	return nil
}

func UpdateUserTier(ctx context.Context, db *pg.DB, u *User) error {
	_, err := db.Model(u).
		Context(ctx).
		WherePK().
		Column("tier").
		Update()
	return err
}
