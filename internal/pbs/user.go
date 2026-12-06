package pbs

// User is a user, /access/users/{userid}.
type User struct {
	UserID    string  `json:"userid"`
	Comment   *string `json:"comment,omitempty"`
	Enable    *bool   `json:"enable,omitempty" pbs:"clear=true"`
	Expire    *int64  `json:"expire,omitempty" pbs:"clear=0"`
	Firstname *string `json:"firstname,omitempty"`
	Lastname  *string `json:"lastname,omitempty"`
	Email     *string `json:"email,omitempty"`
}

// Users are the users.
func (c *Client) Users() Section[User] {
	return newSection[User](c, "/access/users", "userid")
}
