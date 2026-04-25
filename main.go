package main

import (
	"bufio"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"fmt"
	"html/template"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"golang.org/x/crypto/bcrypt"
	_ "modernc.org/sqlite"
)

var sessions = map[string]User{}
var sessionMu sync.RWMutex
var setupRequired = true

type Lesson struct {
	ID      int
	Class   string
	Teacher string
	Subject string
	Room    string
	Day     string
	Period  int
	Week    string
}

type User struct {
	Username string
	Role     string
}

var db *sql.DB

var templates = template.Must(template.New("").Funcs(template.FuncMap{
	"seq": seq,
}).ParseGlob("templates/*.html"))

func main() {
	initDB()

	http.HandleFunc("/setup", setupHandler)
	http.HandleFunc("/login", loginHandler)

	http.HandleFunc("/", requireSetup(homeHandler))

	http.HandleFunc("/add", requireSetup(requireAuth(adminOnly, addLessonHandler)))
	http.HandleFunc("/manage", requireSetup(requireAuth(adminOnly, manageHandler)))
	http.HandleFunc("/delete", requireSetup(requireAuth(adminOnly, deleteHandler)))
	http.HandleFunc("/admin", requireSetup(requireAuth(adminOnly, adminPanelHandler)))

	http.HandleFunc("/class", requireSetup(requireAuth(studentOrAbove, classViewHandler)))
	http.HandleFunc("/teacher", requireSetup(requireAuth(studentOrAbove, teacherViewHandler)))
	http.HandleFunc("/export-teacher", requireSetup(requireAuth(studentOrAbove, exportTeacherHandler)))
	http.HandleFunc("/export/csv", requireSetup(requireAuth(studentOrAbove, exportCSVHandler)))
	http.HandleFunc("/students", requireSetup(requireAuth(teacherOnly, studentsHandler)))
	http.HandleFunc("/add-student", requireSetup(requireAuth(teacherOnly, addStudentHandler)))

	http.HandleFunc("/attendance", requireSetup(requireAuth(teacherOnly, attendanceHandler)))
	http.HandleFunc("/add-attendance", requireSetup(requireAuth(teacherOnly, addAttendanceHandler)))

	http.HandleFunc("/create-user", requireSetup(requireAuth(adminOnly, createUserHandler)))

	http.Handle("/static/", http.StripPrefix("/static/", http.FileServer(http.Dir("static"))))

	fmt.Println("A szerver fut a 0.0.0.0:8075-ös porton!")
	http.ListenAndServe("0.0.0.0:8075", nil)
}

func studentOrAbove(u User) bool {
	return u.Role == "student" || u.Role == "teacher" || u.Role == "admin"
}

func homeHandler(w http.ResponseWriter, r *http.Request) {
	u, ok := getUser(r)
	if !ok {
		http.Redirect(w, r, "/login", http.StatusSeeOther)
		return
	}

	switch u.Role {
	case "admin":
		templates.ExecuteTemplate(w, "index.html", nil)

	case "teacher":
		http.Redirect(w, r, "/attendance", http.StatusSeeOther)

	case "student":
		http.Redirect(w, r, "/class", http.StatusSeeOther)

	default:
		http.Error(w, "ismeretlen role: "+u.Role, 403)
	}
}

func checkFirstRun() {
	row := db.QueryRow(`SELECT COUNT(*) FROM users WHERE role='admin'`)

	var count int
	err := row.Scan(&count)
	if err != nil || count == 0 {
		setupRequired = true
	} else {
		setupRequired = false
	}
}

func requireAuth(check func(User) bool, next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		u, ok := getUser(r)
		if !ok {
			http.Redirect(w, r, "/login", http.StatusSeeOther)
			return
		}

		if !check(u) {
			http.Error(w, "tiltva", 403)
			return
		}

		next(w, r)
	}
}

func adminOnly(u User) bool {
	return u.Role == "admin"
}

func teacherOnly(u User) bool {
	return u.Role == "teacher" || u.Role == "admin"
}

func initDB() {
	var err error
	db, err = sql.Open("sqlite", "szivacs.db")
	if err != nil {
		panic(err)
	}

	sqlStmt := `
	CREATE TABLE IF NOT EXISTS lessons (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		class TEXT,
		teacher TEXT,
		subject TEXT,
		room TEXT,
		day TEXT,
		period INTEGER,
		week TEXT DEFAULT 'A'
	);

	CREATE TABLE IF NOT EXISTS students (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		name TEXT,
		class TEXT
	);

	CREATE TABLE IF NOT EXISTS attendance (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		student_id INTEGER NOT NULL,
		date TEXT NOT NULL,
		status TEXT DEFAULT 'present',
		homework TEXT DEFAULT 'ok',
		equipment TEXT DEFAULT 'ok',
		note TEXT,
		UNIQUE(student_id, date)
	);

	CREATE TABLE IF NOT EXISTS users (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		username TEXT UNIQUE,
		password TEXT,
		role TEXT
	);

	CREATE INDEX IF NOT EXISTS idx_attendance_date ON attendance(date);
	CREATE INDEX IF NOT EXISTS idx_attendance_student ON attendance(student_id);
	`

	_, err = db.Exec(sqlStmt)
	if err != nil {
		panic(err)
	}

	checkFirstRun()
}

func exportTeacherHandler(w http.ResponseWriter, r *http.Request) {

	teacher := r.URL.Query().Get("teacher")
	week := r.URL.Query().Get("week")

	if week == "" {
		week = "A"
	}

	rows, err := db.Query(`
		SELECT day, period, subject, class, room
		FROM lessons
		WHERE teacher=? AND week=?
		ORDER BY period
	`, teacher, week)

	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	defer rows.Close()

	w.Header().Set("Content-Disposition", "attachment; filename=tanar_orarend.csv")
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")

	// 💥 BOM (Excel UTF-8 fix)
	w.Write([]byte("\xEF\xBB\xBF"))

	// 💥 EU Excel separator (nagyon fontos)
	w.Write([]byte("Nap;Óra;Tantárgy;Osztály;Terem\r\n"))

	for rows.Next() {
		var day, subject, class, room string
		var period int

		rows.Scan(&day, &period, &subject, &class, &room)

		line := day + ";" +
			strconv.Itoa(period) + ";" +
			subject + ";" +
			class + ";" +
			room + "\r\n"

		w.Write([]byte(line))
	}
}

func exportCSVHandler(w http.ResponseWriter, r *http.Request) {

	class := r.URL.Query().Get("class")
	week := r.URL.Query().Get("week")

	if week == "" {
		week = "A"
	}

	rows, err := db.Query(`
		SELECT day, period, subject, teacher, room
		FROM lessons
		WHERE class=? AND week=?
		ORDER BY period
	`, class, week)

	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	defer rows.Close()

	w.Header().Set("Content-Disposition", "attachment; filename=orarend.csv")
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")

	// 💥 Excel UTF-8 fix
	w.Write([]byte("\xEF\xBB\xBF"))

	// 💥 EU Excel separator
	w.Write([]byte("Nap;Óra;Tantárgy;Tanár;Terem\r\n"))

	for rows.Next() {
		var day, subject, teacher, room string
		var period int

		rows.Scan(&day, &period, &subject, &teacher, &room)

		line := day + ";" +
			strconv.Itoa(period) + ";" +
			subject + ";" +
			teacher + ";" +
			room + "\r\n"

		w.Write([]byte(line))
	}
}

func requireSetup(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {

		if r.URL.Path == "/setup" || r.URL.Path == "/login" {
			next(w, r)
			return
		}

		if setupRequired {
			http.Redirect(w, r, "/setup", http.StatusSeeOther)
			return
		}

		next(w, r)
	}
}

func setupHandler(w http.ResponseWriter, r *http.Request) {

	if r.Method == http.MethodGet {
		http.ServeFile(w, r, "templates/setup.html")
		return
	}

	username := r.FormValue("username")
	password := r.FormValue("password")

	if username == "" || password == "" {
		http.Error(w, "hiányzó adat", 400)
		return
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		http.Error(w, "hash error", 500)
		return
	}

	_, err = db.Exec(`
		INSERT INTO users (username, password, role)
		VALUES (?, ?, 'admin')
	`, username, string(hash))

	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}

	_ = saveAdminToFile(username, string(hash))

	setupRequired = false

	http.Redirect(w, r, "/login", http.StatusSeeOther)
}

func saveAdminToFile(username, hash string) error {
	f, err := os.OpenFile("logins.txt", os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0644)
	if err != nil {
		return err
	}
	defer f.Close()

	_, err = f.WriteString(username + ":" + hash + ":admin\n")
	return err
}

func addLessonHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Redirect(w, r, "/", http.StatusSeeOther)
		return
	}

	r.ParseForm()

	period, _ := strconv.Atoi(r.FormValue("period"))
	teacher := r.FormValue("teacher")
	day := r.FormValue("day")
	week := r.FormValue("week")

	var count int
	err := db.QueryRow(`
		SELECT COUNT(*) FROM lessons
		WHERE teacher=? AND day=? AND period=? AND week=?
	`, teacher, day, period, week).Scan(&count)

	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}

	if count > 0 {
		http.Error(w, "Tanár ütközés!", 400)
		return
	}

	_, err = db.Exec(`
		INSERT INTO lessons (class, teacher, subject, room, day, period, week)
		VALUES (?, ?, ?, ?, ?, ?, ?)
	`,
		r.FormValue("class"),
		teacher,
		r.FormValue("subject"),
		r.FormValue("room"),
		day,
		period,
		week,
	)

	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}

	http.Redirect(w, r, "/", http.StatusSeeOther)
}

func classViewHandler(w http.ResponseWriter, r *http.Request) {

	class := r.URL.Query().Get("class")
	week := r.URL.Query().Get("week")

	if class == "" {
		templates.ExecuteTemplate(w, "class_select.html", nil)
		return
	}

	if week == "" {
		week = "A"
	}

	rows, err := db.Query(`
		SELECT id, class, teacher, subject, room, day, period, week
		FROM lessons
		WHERE class=? AND week=?
	`, class, week)

	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	defer rows.Close()

	days := []string{"Hétfő", "Kedd", "Szerda", "Csütörtök", "Péntek"}
	grid := make(map[int]map[string]Lesson)

	for rows.Next() {
		var l Lesson
		rows.Scan(&l.ID, &l.Class, &l.Teacher, &l.Subject, &l.Room, &l.Day, &l.Period, &l.Week)

		if grid[l.Period] == nil {
			grid[l.Period] = make(map[string]Lesson)
		}
		grid[l.Period][l.Day] = l
	}

	data := struct {
		Days       []string
		Grid       map[int]map[string]Lesson
		MaxPeriods int
		Class      string
		Week       string
	}{
		Days:       days,
		Grid:       grid,
		MaxPeriods: 8,
		Class:      class,
		Week:       week,
	}

	templates.ExecuteTemplate(w, "class_grid.html", data)
}

func teacherViewHandler(w http.ResponseWriter, r *http.Request) {

	teacher := r.URL.Query().Get("teacher")
	week := r.URL.Query().Get("week")

	if teacher == "" {
		http.Error(w, "hiányzó teacher", 400)
		return
	}

	if week == "" {
		week = "A"
	}

	rows, err := db.Query(`
		SELECT id, class, teacher, subject, room, day, period, week
		FROM lessons
		WHERE teacher=? AND week=?
	`, teacher, week)

	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	defer rows.Close()

	days := []string{"Hétfő", "Kedd", "Szerda", "Csütörtök", "Péntek"}
	grid := make(map[int]map[string]Lesson)

	for rows.Next() {
		var l Lesson
		rows.Scan(&l.ID, &l.Class, &l.Teacher, &l.Subject, &l.Room, &l.Day, &l.Period, &l.Week)

		if grid[l.Period] == nil {
			grid[l.Period] = make(map[string]Lesson)
		}
		grid[l.Period][l.Day] = l
	}

	data := struct {
		Days       []string
		Grid       map[int]map[string]Lesson
		MaxPeriods int
		Teacher    string
		Week       string
	}{
		Days:       days,
		Grid:       grid,
		MaxPeriods: 8,
		Teacher:    teacher,
		Week:       week,
	}

	templates.ExecuteTemplate(w, "teacher_grid.html", data)
}

func manageHandler(w http.ResponseWriter, r *http.Request) {
	rows, err := db.Query(`
		SELECT id, class, teacher, subject, room, day, period, week
		FROM lessons
		ORDER BY day, period
	`)
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	defer rows.Close()

	var lessons []Lesson

	for rows.Next() {
		var l Lesson
		rows.Scan(&l.ID, &l.Class, &l.Teacher, &l.Subject, &l.Room, &l.Day, &l.Period, &l.Week)
		lessons = append(lessons, l)
	}

	templates.ExecuteTemplate(w, "manage.html", map[string]any{
		"Lessons": lessons,
	})
}

func deleteHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		return
	}

	id := r.FormValue("id")

	_, err := db.Exec("DELETE FROM lessons WHERE id=?", id)
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}

	http.Redirect(w, r, "/manage", http.StatusSeeOther)
}

func seq(start, end int) []int {
	var s []int
	for i := start; i <= end; i++ {
		s = append(s, i)
	}
	return s
}

func addStudentHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != "POST" {
		return
	}

	r.ParseForm()

	_, err := db.Exec(`
		INSERT INTO students (name, class)
		VALUES (?, ?)
	`,
		r.FormValue("name"),
		r.FormValue("class"),
	)

	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}

	http.Redirect(w, r, "/students", http.StatusSeeOther)
}

func studentsHandler(w http.ResponseWriter, r *http.Request) {
	class := r.URL.Query().Get("class")

	var rows *sql.Rows
	var err error

	if class == "" {
		rows, err = db.Query(`
			SELECT id, name, class
			FROM students
		`)
	} else {
		rows, err = db.Query(`
			SELECT id, name, class
			FROM students
			WHERE class=?
		`, class)
	}

	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	defer rows.Close()

	type Student struct {
		ID    int
		Name  string
		Class string
	}

	var students []Student

	for rows.Next() {
		var s Student
		rows.Scan(&s.ID, &s.Name, &s.Class)
		students = append(students, s)
	}

	templates.ExecuteTemplate(w, "students.html", students)
}

func addAttendanceHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != "POST" {
		return
	}

	r.ParseForm()

	id := r.FormValue("student_id")
	date := r.FormValue("date")
	class := r.FormValue("class")

	if date == "" {
		date = time.Now().Format("2006-01-02")
	}

	status := r.FormValue("status")
	homework := r.FormValue("homework")
	equipment := r.FormValue("equipment")

	var curStatus, curHW, curEq string

	err := db.QueryRow(`
		SELECT status, homework, equipment
		FROM attendance
		WHERE student_id=? AND date=?
	`, id, date).Scan(&curStatus, &curHW, &curEq)

	if err != nil {
		curStatus = "present"
		curHW = "ok"
		curEq = "ok"
	}

	switch status {
	case "absent":
		curStatus = "absent"
		curHW = "ok"
		curEq = "ok"
	case "present":
		curStatus = "present"
	}

	if curStatus == "present" {
		if homework != "" {
			if curHW == "missing" {
				curHW = "ok"
			} else {
				curHW = "missing"
			}
		}

		if equipment != "" {
			if curEq == "missing" {
				curEq = "ok"
			} else {
				curEq = "missing"
			}
		}
	}

	_, err = db.Exec(`
		INSERT INTO attendance (student_id, date, status, homework, equipment)
		VALUES (?, ?, ?, ?, ?)
		ON CONFLICT(student_id, date) DO UPDATE SET
			status=excluded.status,
			homework=excluded.homework,
			equipment=excluded.equipment
	`,
		id, date, curStatus, curHW, curEq,
	)

	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}

	http.Redirect(w, r, "/attendance?class="+class+"&date="+date, http.StatusSeeOther)
}

func attendanceHandler(w http.ResponseWriter, r *http.Request) {
	class := r.URL.Query().Get("class")
	date := r.URL.Query().Get("date")

	if date == "" {
		date = time.Now().Format("2006-01-02")
	}

	type Student struct {
		ID    int
		Name  string
		Class string
	}

	type Att struct {
		Status    string
		Homework  string
		Equipment string
	}

	students := []Student{}
	attMap := map[int]Att{}

	if class != "" {
		rows, _ := db.Query(`
			SELECT id, name, class
			FROM students
			WHERE class=?
		`, class)
		defer rows.Close()

		for rows.Next() {
			var s Student
			rows.Scan(&s.ID, &s.Name, &s.Class)
			students = append(students, s)
		}

		rows2, _ := db.Query(`
			SELECT student_id, status, homework, equipment
			FROM attendance
			WHERE date=?
		`, date)
		defer rows2.Close()

		for rows2.Next() {
			var id int
			var a Att
			rows2.Scan(&id, &a.Status, &a.Homework, &a.Equipment)
			attMap[id] = a
		}
	}

	templates.ExecuteTemplate(w, "attendance.html", map[string]any{
		"Students":      students,
		"AttendanceMap": attMap,
		"SelectedDate":  date,
		"SelectedClass": class,
	})
}

func loginHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.ServeFile(w, r, "templates/login.html")
		return
	}

	username := r.FormValue("username")
	password := r.FormValue("password")

	file, err := os.Open("logins.txt")
	if err != nil {
		http.Error(w, "login file error", 500)
		return
	}
	defer file.Close()

	scanner := bufio.NewScanner(file)

	for scanner.Scan() {
		parts := strings.Split(scanner.Text(), ":")
		if len(parts) != 3 {
			continue
		}

		if parts[0] == username {
			if bcrypt.CompareHashAndPassword([]byte(parts[1]), []byte(password)) == nil {

				token := generateToken()

				sessionMu.Lock()
				sessions[token] = User{
					Username: username,
					Role:     parts[2],
				}
				sessionMu.Unlock()

				http.SetCookie(w, &http.Cookie{
					Name:     "session",
					Value:    token,
					Path:     "/",
					HttpOnly: true,
				})

				http.Redirect(w, r, "/", http.StatusSeeOther)
				return
			}
		}
	}

	http.Error(w, "hibás login", 401)
}
func generateToken() string {
	b := make([]byte, 32)
	rand.Read(b)
	return hex.EncodeToString(b)
}

func getUser(r *http.Request) (User, bool) {
	c, err := r.Cookie("session")
	if err != nil {
		return User{}, false
	}

	sessionMu.RLock()
	u, ok := sessions[c.Value]
	sessionMu.RUnlock()

	return u, ok
}

func createUserHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Redirect(w, r, "/", http.StatusSeeOther)
		return
	}

	u, ok := getUser(r)
	if !ok || u.Role != "admin" {
		http.Error(w, "tiltva", 403)
		return
	}

	username := r.FormValue("username")
	password := r.FormValue("password")
	role := r.FormValue("role")

	if username == "" || password == "" {
		http.Error(w, "hiányzó adat", 400)
		return
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		http.Error(w, "hash error", 500)
		return
	}

	f, err := os.OpenFile("logins.txt", os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0644)
	if err != nil {
		http.Error(w, "file error", 500)
		return
	}
	defer f.Close()

	line := username + ":" + string(hash) + ":" + role + "\n"
	f.WriteString(line)

	http.Redirect(w, r, "/", http.StatusSeeOther)
}

func adminPanelHandler(w http.ResponseWriter, r *http.Request) {
	u, ok := getUser(r)
	if !ok {
		http.Redirect(w, r, "/login", http.StatusSeeOther)
		return
	}

	if !adminOnly(u) {
		http.Error(w, "tiltva", 403)
		return
	}

	type Lesson struct {
		ID      int
		Class   string
		Teacher string
		Subject string
		Day     string
	}

	rows, _ := db.Query("SELECT id, class, teacher, subject, day FROM lessons")
	defer rows.Close()

	var data []Lesson

	for rows.Next() {
		var l Lesson
		rows.Scan(&l.ID, &l.Class, &l.Teacher, &l.Subject, &l.Day)
		data = append(data, l)
	}

	templates.ExecuteTemplate(w, "admin.html", data)
}
