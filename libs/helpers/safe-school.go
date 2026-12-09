package helpers

import (
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// AuthRoleName returns the normalized role name of the authenticated user.
func AuthRoleName(ctx *gin.Context, db *gorm.DB) string {
	var role string
	db.Table("roles").Select("lower(replace(name, '-', '_'))").Where("id = ?", ctx.GetString("role_id")).Scan(&role)
	return role
}

// IsSafeSchoolStaff reports whether a role may receive and handle SOS alerts and bullying reports.
func IsSafeSchoolStaff(role string) bool {
	return IsRole(role, "instructor") || IsRole(role, "institution_admin") || IsRole(role, "super_admin")
}

// SafeSchoolResponderIDs returns the instructors of every group the student belongs to.
// When the student has no group instructor, every instructor of the institution is used.
func SafeSchoolResponderIDs(db *gorm.DB, institutionID, studentID string) []string {
	var ids []string
	db.Raw(`SELECT DISTINCT teacher.user_id::text FROM learning_group_members student
		JOIN learning_group_members teacher ON teacher.learning_group_id = student.learning_group_id
			AND teacher.role_in_group = 'instructor' AND teacher.deleted_at IS NULL
		WHERE student.user_id = ? AND student.deleted_at IS NULL`, studentID).Scan(&ids)
	if len(ids) > 0 {
		return ids
	}
	var staff []struct {
		ID   string
		Role string
	}
	db.Raw(`SELECT u.id::text AS id, lower(replace(r.name, '-', '_')) AS role FROM users u
		JOIN roles r ON r.id = u.role_id
		WHERE u.institution_id = ? AND u.deleted_at IS NULL AND u.status = 'active'`, institutionID).Scan(&staff)
	for _, user := range staff {
		if IsRole(user.Role, "instructor") {
			ids = append(ids, user.ID)
		}
	}
	return ids
}

// StudentGroupName returns the first school class name of a student.
func StudentGroupName(db *gorm.DB, studentID string) string {
	var name string
	db.Raw(`SELECT lg.name FROM learning_group_members m JOIN learning_groups lg ON lg.id = m.learning_group_id
		WHERE m.user_id = ? AND m.role_in_group = 'student' AND m.deleted_at IS NULL AND lg.deleted_at IS NULL
		ORDER BY lg.created_at DESC LIMIT 1`, studentID).Scan(&name)
	return name
}
