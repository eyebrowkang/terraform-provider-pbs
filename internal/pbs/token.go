package pbs

import (
	"context"
	"net/http"
)

// Token is a user's API token, /access/users/{userid}/token/{token-name}. PBS returns its
// secret only when it creates the token and when it regenerates the secret.
type Token struct {
	Comment *string `json:"comment,omitempty"`
	Enable  *bool   `json:"enable,omitempty" pbs:"clear=true"`
	Expire  *int64  `json:"expire,omitempty" pbs:"clear=0"`
}

// Tokens are the user's API tokens, by name. PBS lists them whether the user exists or not.
func (c *Client) Tokens(userid string) Section[Token] {
	return newSection[Token](c, "/access/users"+path(userid, "token"), "token-name")
}

// CreateToken creates the user's API token and returns its secret.
func (c *Client) CreateToken(ctx context.Context, userid, name string, t Token) (string, error) {
	var created struct {
		Value string `json:"value"`
	}
	err := c.do(ctx, http.MethodPost, "/access/users"+path(userid, "token", name), nil, t, &created)
	return created.Value, err
}

// RegenerateToken gives the user's API token a new secret and returns it.
func (c *Client) RegenerateToken(ctx context.Context, userid, name string) (string, error) {
	var regenerated struct {
		Secret string `json:"secret"`
	}
	err := c.do(ctx, http.MethodPut, "/access/users"+path(userid, "token", name), nil,
		map[string]bool{"regenerate": true}, &regenerated)
	return regenerated.Secret, err
}
