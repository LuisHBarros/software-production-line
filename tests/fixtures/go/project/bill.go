// Package bill calculates what each person pays. All amounts are in cents.
package bill

// Split divides a total between people. The parts differ by at most one cent.
func Split(total, people int) []int {
	parts := make([]int, people)
	for i := range parts {
		parts[i] = total / people
	}
	return parts
}
