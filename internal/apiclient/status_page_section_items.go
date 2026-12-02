package apiclient

import (
	"encoding/json"
	"fmt"
)

// StatusPageSectionItem is an item within a status page section: a monitor, or
// a manual component whose status is set by hand.
type StatusPageSectionItem struct {
	ID            int     `json:"id"`
	SectionID     int     `json:"sectionId"`
	Type          string  `json:"type"`
	MonitorID     *int    `json:"monitorId"`
	Status        *string `json:"status"`
	StartDate     *string `json:"startDate"`
	EffectiveName string  `json:"effectiveName"`
	DisplayName   *string `json:"displayName"`
	Position      int     `json:"position"`
	Enabled       bool    `json:"enabled"`
}

// StatusPageSectionItemInput creates or replaces a section item. The type of
// an existing item cannot be changed.
type StatusPageSectionItemInput struct {
	Type        string  `json:"type"`
	MonitorID   *int    `json:"monitorId,omitempty"`
	DisplayName *string `json:"displayName"`
	StartDate   *string `json:"startDate,omitempty"`
	Position    *int    `json:"position,omitempty"`
	Enabled     bool    `json:"enabled"`
}

func statusPageSectionItemPath(statusPageID, sectionID int) string {
	return fmt.Sprintf("/api/v1/status-page/%d/section/%d/item", statusPageID, sectionID)
}

func decodeStatusPageSectionItem(body []byte) (*StatusPageSectionItem, error) {
	var result StatusPageSectionItem
	if err := json.Unmarshal(body, &result); err != nil {
		return nil, fmt.Errorf("unmarshaling status page section item: %w", err)
	}
	return &result, nil
}

func (c *Client) CreateStatusPageSectionItem(statusPageID, sectionID int, input StatusPageSectionItemInput) (*StatusPageSectionItem, error) {
	body, err := c.post(statusPageSectionItemPath(statusPageID, sectionID), input)
	if err != nil {
		return nil, err
	}
	return decodeStatusPageSectionItem(body)
}

func (c *Client) GetStatusPageSectionItem(statusPageID, sectionID, id int) (*StatusPageSectionItem, error) {
	body, err := c.get(fmt.Sprintf("%s/%d", statusPageSectionItemPath(statusPageID, sectionID), id))
	if err != nil {
		return nil, err
	}
	return decodeStatusPageSectionItem(body)
}

func (c *Client) UpdateStatusPageSectionItem(statusPageID, sectionID, id int, input StatusPageSectionItemInput) (*StatusPageSectionItem, error) {
	body, err := c.put(fmt.Sprintf("%s/%d", statusPageSectionItemPath(statusPageID, sectionID), id), input)
	if err != nil {
		return nil, err
	}
	return decodeStatusPageSectionItem(body)
}

// SetStatusPageComponentStatus sets the status shown for a manual component.
func (c *Client) SetStatusPageComponentStatus(statusPageID, sectionID, id int, status string) (*StatusPageSectionItem, error) {
	payload := struct {
		Status string `json:"status"`
	}{Status: status}
	body, err := c.put(fmt.Sprintf("%s/%d/status", statusPageSectionItemPath(statusPageID, sectionID), id), payload)
	if err != nil {
		return nil, err
	}
	return decodeStatusPageSectionItem(body)
}

func (c *Client) DeleteStatusPageSectionItem(statusPageID, sectionID, id int) error {
	return c.delete(fmt.Sprintf("%s/%d", statusPageSectionItemPath(statusPageID, sectionID), id))
}
