package firebase

import (
	"context"
	"encoding/json"
	"fmt"
	"os"

	"kasirin-backend/internal/config"

	"cloud.google.com/go/firestore"
	firebase "firebase.google.com/go/v4"
	"firebase.google.com/go/v4/auth"
	"google.golang.org/api/option"
)

type Client struct {
	App   *firebase.App
	Auth  *auth.Client
	Store *firestore.Client
}

func New(ctx context.Context, cfg config.Config) (*Client, error) {
	var credentialOption option.ClientOption

	// Production Vercel: gunakan Service Account JSON dari environment.
	serviceAccountJSON := os.Getenv("FIREBASE_SERVICE_ACCOUNT_JSON")

	if serviceAccountJSON != "" {
		var credentials map[string]interface{}

		if err := json.Unmarshal(
			[]byte(serviceAccountJSON),
			&credentials,
		); err != nil {
			return nil, fmt.Errorf(
				"FIREBASE_SERVICE_ACCOUNT_JSON tidak valid: %w",
				err,
			)
		}

		credentialOption = option.WithCredentialsJSON(
			[]byte(serviceAccountJSON),
		)
	} else {
		// Local development: gunakan file serviceAccountKey.json.
		if _, err := os.Stat(cfg.CredentialsFile); err != nil {
			return nil, fmt.Errorf(
				"service account tidak ditemukan di %q: %w",
				cfg.CredentialsFile,
				err,
			)
		}

		credentialOption = option.WithCredentialsFile(
			cfg.CredentialsFile,
		)
	}

	app, err := firebase.NewApp(
		ctx,
		&firebase.Config{
			ProjectID:     cfg.ProjectID,
			StorageBucket: cfg.StorageBucket,
		},
		credentialOption,
	)
	if err != nil {
		return nil, fmt.Errorf("firebase init: %w", err)
	}

	authClient, err := app.Auth(ctx)
	if err != nil {
		return nil, fmt.Errorf("firebase auth init: %w", err)
	}

	storeClient, err := app.Firestore(ctx)
	if err != nil {
		return nil, fmt.Errorf("firebase firestore init: %w", err)
	}

	return &Client{
		App:   app,
		Auth:  authClient,
		Store: storeClient,
	}, nil
}

func (c *Client) Close() error {
	return c.Store.Close()
}
