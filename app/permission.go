package app

import (
	"context"
	"errors"

	"github.com/idityage/goagent/coding"
	"github.com/idityage/goagent/session"
)

type RecordingPermissionPolicy struct {
	Policy coding.PermissionPolicy
	Store  *session.Store
}

func (p RecordingPermissionPolicy) Allow(ctx context.Context, request coding.PermissionRequest) error {
	policy := p.Policy
	if policy == nil {
		policy = coding.DenyMutatingPolicy{}
	}
	err := policy.Allow(ctx, request)
	if p.Store != nil && request.Action != coding.ActionRead {
		reason := ""
		if err != nil {
			reason = err.Error()
		}
		persistErr := p.Store.Append(session.NewPermissionDecision(string(request.Action), request.Path, request.Command, err == nil, reason))
		if persistErr != nil {
			if err != nil {
				return errors.Join(err, persistErr)
			}
			return persistErr
		}
	}
	return err
}
