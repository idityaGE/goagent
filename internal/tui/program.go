package tui

import (
	"context"
	"fmt"

	"github.com/idityage/goagent/app"
	tea "charm.land/bubbletea/v2"
)

func Run(ctx context.Context, cfg app.SessionConfig) error {
	policy := NewTUIPermissionPolicy()
	cfg.PermissionPolicy = policy

	var sess *app.CodingSession
	var err error
	if cfg.SessionID == "latest" {
		cfg.SessionID = ""
		sess, err = app.LoadLatest(ctx, cfg)
		if err != nil {
			sess, err = app.Load(ctx, cfg)
		}
	} else {
		sess, err = app.Load(ctx, cfg)
	}
	if err != nil {
		return fmt.Errorf("load session: %w", err)
	}

	m := NewModel(sess, cfg, policy)
	p := tea.NewProgram(m)
	_, err = p.Run()
	return err
}
