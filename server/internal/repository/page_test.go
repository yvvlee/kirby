package repository

import (
	"errors"
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestNormalizePageUsesDefaultsAndCap(t *testing.T) {
	assert.Equal(t, PageRequest{
		Page:  1,
		Limit: DefaultPageSize,
	}, NormalizePage(PageRequest{Page: -1}))
	assert.Equal(t, PageRequest{
		Page:  7,
		Limit: MaxPageSize,
	}, NormalizePage(PageRequest{
		Page:  7,
		Limit: MaxPageSize + 1,
	}))
}

func TestErrorsCanBeClassified(t *testing.T) {
	assert.True(t, errors.Is(Missing("project"), ErrNotFound))
	assert.True(t, errors.Is(Unchanged("project"), ErrNoRowsAffected))
	assert.True(t, errors.Is(fmt.Errorf("%w: %s", ErrInvalidArgument, "environment_id"), ErrInvalidArgument))
}
