package apiclient

import (
	"encoding/json"
	"fmt"
	"net/url"
	"strconv"
)

// IncidentComponent is a manual status page component an incident affects.
type IncidentComponent struct {
	ItemID int    `json:"itemId"`
	Status string `json:"status"`
}

type Incident struct {
	ID int `json:"id"`
	// MonitorID is nil for an incident reported on a status page.
	MonitorID *int `json:"monitorId"`
	// StatusPageID is set for an incident reported on a status page, about its
	// manual components.
	StatusPageID *int                `json:"statusPageId"`
	Name         string              `json:"name"`
	Components   []IncidentComponent `json:"components"`
	Message      *string             `json:"message"`
	Priority     *string             `json:"priority"`
	Resolved     bool                `json:"resolved"`
	ResolvedAt   *string             `json:"resolvedAt"`
	CreatedAt    string              `json:"createdAt"`
}

// IncidentInput creates an incident on a monitor (MonitorID), or on a custom
// status page about its manual components (StatusPageID, Title, Components).
type IncidentInput struct {
	MonitorID         *int                `json:"monitorId,omitempty"`
	StatusPageID      *int                `json:"statusPageId,omitempty"`
	Title             *string             `json:"title,omitempty"`
	Components        []IncidentComponent `json:"components,omitempty"`
	Message           *string             `json:"message,omitempty"`
	Priority          *string             `json:"priority,omitempty"`
	NotifySubscribers *bool               `json:"notifySubscribers,omitempty"`
}

func (c *Client) CreateIncident(input IncidentInput) (*Incident, error) {
	body, err := c.post("/api/v1/incident", input)
	if err != nil {
		return nil, err
	}
	var result Incident
	if err := json.Unmarshal(body, &result); err != nil {
		return nil, fmt.Errorf("unmarshaling incident: %w", err)
	}
	return &result, nil
}

func (c *Client) GetIncident(id int) (*Incident, error) {
	body, err := c.get(fmt.Sprintf("/api/v1/incident/%d", id))
	if err != nil {
		return nil, err
	}
	var result Incident
	if err := json.Unmarshal(body, &result); err != nil {
		return nil, fmt.Errorf("unmarshaling incident: %w", err)
	}
	return &result, nil
}

// ResolveIncident resolves an incident. notifySubscribers says whether the
// subscribers of status pages showing the incident are told; nil leaves the
// server default (they are).
func (c *Client) ResolveIncident(id int, notifySubscribers *bool) (*Incident, error) {
	var payload any
	if notifySubscribers != nil {
		payload = struct {
			NotifySubscribers bool `json:"notifySubscribers"`
		}{NotifySubscribers: *notifySubscribers}
	}
	body, err := c.post(fmt.Sprintf("/api/v1/incident/%d/resolve", id), payload)
	if err != nil {
		return nil, err
	}
	var result Incident
	if err := json.Unmarshal(body, &result); err != nil {
		return nil, fmt.Errorf("unmarshaling incident: %w", err)
	}
	return &result, nil
}

// SetIncidentComponents replaces the manual components an open status page
// incident affects.
func (c *Client) SetIncidentComponents(id int, components []IncidentComponent) (*Incident, error) {
	payload := struct {
		Components []IncidentComponent `json:"components"`
	}{Components: components}
	body, err := c.put(fmt.Sprintf("/api/v1/incident/%d/components", id), payload)
	if err != nil {
		return nil, err
	}
	var result Incident
	if err := json.Unmarshal(body, &result); err != nil {
		return nil, fmt.Errorf("unmarshaling incident: %w", err)
	}
	return &result, nil
}

func (c *Client) DeleteIncident(id int) error {
	return c.delete(fmt.Sprintf("/api/v1/incident/%d", id))
}

func (c *Client) ListIncidents() ([]Incident, error) {
	return AutoPaginate[Incident](c, "/api/v1/incident")
}

// IncidentListFilters contains optional filters for listing incidents.
type IncidentListFilters struct {
	Status    *string // "open" or "resolved"
	Type      *string // "manual" or "system"
	Priority  *string // "low", "medium", "high", "critical"
	MonitorID *int
}

func (c *Client) ListIncidentsFiltered(filters IncidentListFilters) ([]Incident, error) {
	params := url.Values{}
	if filters.Status != nil {
		params.Set("status", *filters.Status)
	}
	if filters.Type != nil {
		params.Set("type", *filters.Type)
	}
	if filters.Priority != nil {
		params.Set("priority", *filters.Priority)
	}
	if filters.MonitorID != nil {
		params.Set("monitorId", strconv.Itoa(*filters.MonitorID))
	}

	path := "/api/v1/incident"
	if encoded := params.Encode(); encoded != "" {
		path += "?" + encoded
	}
	return AutoPaginate[Incident](c, path)
}
