package apps

import (
	"context"
	"testing"

	"github.com/google/uuid"
)

func TestDefaultRouteUsers(t *testing.T) {
	ctx := context.Background()
	e := setup(t)
	provider, model, route := uuid.New(), uuid.New(), uuid.New()
	for _, statement := range []struct {
		sql  string
		args []any
	}{
		{`insert into providers (id, slug, kind) values ($1, 'p', 'openai')`, []any{provider}},
		{`insert into models (id, slug, provider_id, provider_model, display_name) values ($1, 'm', $2, 'm', 'M')`, []any{model, provider}},
		{`insert into routes (id, name, primary_model_id) values ($1, 'r', $2)`, []any{route, model}},
	} {
		if _, err := e.db.Pool.Exec(ctx, statement.sql, statement.args...); err != nil {
			t.Fatal(err)
		}
	}
	live, gone := e.newApp(t, "Live"), e.newApp(t, "Gone")
	for _, app := range []Application{live, gone} {
		e.call(t, "PATCH", "/applications/"+app.ID.String(), `{"default_route_id":"`+route.String()+`"}`, 200, nil)
	}
	e.call(t, "DELETE", "/applications/"+gone.ID.String(), "", 204, nil)

	users, err := e.module.DefaultRouteUsers(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(users[route]) != 1 || users[route][0] != "Live" {
		t.Errorf("users: %v", users)
	}
	if err := e.module.ReleaseDefaultRoute(ctx, route); err != nil {
		t.Fatal(err)
	}
	var holders []string
	rows := e.db.Pool.QueryRow(ctx, `select array_agg(name order by name) from applications where default_route_id is not null`)
	if err := rows.Scan(&holders); err != nil {
		t.Fatal(err)
	}
	if len(holders) != 1 || holders[0] != "Live" {
		t.Errorf("only the deleted application is released: %v", holders)
	}
}
