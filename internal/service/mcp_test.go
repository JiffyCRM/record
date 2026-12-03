package service

import (
	"testing"

	recordv1 "github.com/JiffyCRM/record/api/record/v1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestMCPDescribe_ReturnsTools(t *testing.T) {
	svc := &RecordService{}

	resp, err := svc.MCPDescribe(nil, &recordv1.MCPDescribeRequest{
		OrganizationId: "org-1",
		UserId:         "user-1",
	})
	require.NoError(t, err)
	require.NotNil(t, resp)

	// Should advertise all 5 record tools
	toolNames := make(map[string]bool)
	for _, tool := range resp.GetTools() {
		toolNames[tool.GetName()] = true
	}

	assert.True(t, toolNames["CreateRecord"], "CreateRecord tool should be advertised")
	assert.True(t, toolNames["GetRecord"], "GetRecord tool should be advertised")
	assert.True(t, toolNames["UpdateRecord"], "UpdateRecord tool should be advertised")
	assert.True(t, toolNames["DeleteRecord"], "DeleteRecord tool should be advertised")
	assert.True(t, toolNames["ListRecords"], "ListRecords tool should be advertised")
	assert.Len(t, resp.GetTools(), 5, "exactly 5 tools expected")

	// All tools should require a permission
	for _, tool := range resp.GetTools() {
		assert.True(t, tool.GetRequiresPermission(), "tool %s should require permission", tool.GetName())
		assert.NotEmpty(t, tool.GetPermissionCode(), "tool %s should have a permission code", tool.GetName())
		assert.NotEmpty(t, tool.GetSchema(), "tool %s should have a JSON schema", tool.GetName())
		assert.NotEmpty(t, tool.GetDescription(), "tool %s should have a description", tool.GetName())
	}
}

func TestMCPDescribe_PermissionCodes(t *testing.T) {
	svc := &RecordService{}

	resp, err := svc.MCPDescribe(nil, &recordv1.MCPDescribeRequest{})
	require.NoError(t, err)

	expected := map[string]string{
		"CreateRecord": "record.create",
		"GetRecord":    "record.read",
		"UpdateRecord": "record.update",
		"DeleteRecord": "record.delete",
		"ListRecords":  "record.read",
	}

	for _, tool := range resp.GetTools() {
		expectedCode, ok := expected[tool.GetName()]
		require.True(t, ok, "unexpected tool %s", tool.GetName())
		assert.Equal(t, expectedCode, tool.GetPermissionCode())
	}
}

func TestMCPDescribe_Version(t *testing.T) {
	svc := &RecordService{}

	resp, err := svc.MCPDescribe(nil, &recordv1.MCPDescribeRequest{})
	require.NoError(t, err)
	assert.Equal(t, "v0.1.0", resp.GetServerVersion())
	assert.Greater(t, resp.GetGeneratedAt(), int64(0))
}

func TestMCPDescribe_ImplementsRecordServiceServer(t *testing.T) {
	var _ recordv1.RecordServiceServer = (*RecordService)(nil)
}
