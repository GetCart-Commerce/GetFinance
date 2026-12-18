package connectors

import (
	"context"
	"encoding/json"
	"fmt"
)

// PlaceholderProvider advertises upcoming extensible connectors in /connectors/catalog.
type PlaceholderProvider struct {
	meta ProviderMeta
}

func (p *PlaceholderProvider) Metadata() ProviderMeta {
	return p.meta
}

func (p *PlaceholderProvider) Tools() []ToolDef {
	return nil
}

func (p *PlaceholderProvider) ExecuteTool(_ context.Context, _ Credentials, toolName string, _ json.RawMessage) (any, error) {
	return nil, fmt.Errorf("connector %s is coming soon (tool %s unavailable)", p.meta.DisplayName, toolName)
}

func (p *PlaceholderProvider) TestConnection(_ context.Context, _ Credentials) error {
	return fmt.Errorf("connector %s is coming soon", p.meta.DisplayName)
}

func (p *PlaceholderProvider) RefreshIfNeeded(_ context.Context, _ Credentials) (*RefreshedCreds, error) {
	return nil, nil
}

// UpcomingPlaceholders returns metadata-only connectors shown on the Connections page.
func UpcomingPlaceholders() []Provider {
	return []Provider{
		&PlaceholderProvider{
			meta: ProviderMeta{
				ID:           "google_docs",
				DisplayName:  "Google Docs",
				Description:  "Read shared budget notes, receipts, and financial planning documents directly from the AI Agent.",
				Status:       "coming_soon",
				AuthType:     "oauth2",
				Capabilities: []string{"Read financial notes", "Export monthly summaries"},
				Tools:        []string{"gdocs_read_doc", "gdocs_append_summary"},
			},
		},
		&PlaceholderProvider{
			meta: ProviderMeta{
				ID:           "gdrive",
				DisplayName:  "Google Drive",
				Description:  "Auto-discover bank statement PDFs and tax receipts saved in a dedicated Drive folder.",
				Status:       "coming_soon",
				AuthType:     "oauth2",
				Capabilities: []string{"List statement folders", "Import PDF statements"},
				Tools:        []string{"gdrive_list_files", "gdrive_download_statement"},
			},
		},
	}
}
