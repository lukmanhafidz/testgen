package testmocks

import (
	"context"

	"github.com/stretchr/testify/mock"
)

type MockHostMarsInterface struct {
	mock.Mock
}

func NewMockHostMarsInterface(t interface {
	mock.TestingT
	Cleanup(func())
}) *MockHostMarsInterface {
	m := &MockHostMarsInterface{}
	m.Mock.Test(t)
	t.Cleanup(func() { m.AssertExpectations(t) })
	return m
}

func (m *MockHostMarsInterface) SetStatus(ctx context.Context, id string) error {
	args := m.Called(ctx, id)
	return args.Error(0)
}
