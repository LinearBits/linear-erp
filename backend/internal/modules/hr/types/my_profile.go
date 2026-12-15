package types

// MyEmployeeProfile is the signed-in user's own employee record as shown on
// My Profile. HR-owned fields (name, badge, number, job title) are read-only.
type MyEmployeeProfile struct {
	ID                    string `json:"id"`
	FullName              string `json:"full_name"`
	Email                 string `json:"email"`
	Phone                 string `json:"phone"`
	BadgeID               string `json:"badge_id"`
	EmployeeNumber        string `json:"employee_number"`
	JobTitle              string `json:"job_title"`
	EmergencyContactName  string `json:"emergency_contact_name"`
	EmergencyContactPhone string `json:"emergency_contact_phone"`
	PhotoURL              string `json:"photo_url"`
}

// GetMyEmployeeProfileRequest takes no input: the employee is the caller's own.
type GetMyEmployeeProfileRequest struct{}

// MyEmployeeProfileResponse carries the caller's employee in the current
// company, or a null employee when the user is not linked to one there.
type MyEmployeeProfileResponse struct {
	Employee *MyEmployeeProfile `json:"employee"`
}

// UpdateMyEmployeeProfileRequest changes the caller's self-service fields.
// Absent fields are left as they are; an empty string clears the field.
type UpdateMyEmployeeProfileRequest struct {
	Phone                 *string `json:"phone,omitempty"`
	EmergencyContactName  *string `json:"emergency_contact_name,omitempty"`
	EmergencyContactPhone *string `json:"emergency_contact_phone,omitempty"`
	PhotoURL              *string `json:"photo_url,omitempty"`
}
