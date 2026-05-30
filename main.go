package main

import (
	"database/sql"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"math"
	"net/http"
	"strconv"
	"strings"

	_ "github.com/mattn/go-sqlite3"
)

const KFactor = 32.0

type Student struct {
	ID       int64   `json:"id"`
	Nickname string  `json:"nickname"`
	Elo      float64 `json:"elo"`
	AgeGroup string  `json:"age_group"`
	JoinDate string  `json:"join_date"`
}

type Match struct {
	ID             int64   `json:"id"`
	WhiteID        int64   `json:"white_id"`
	BlackID        int64   `json:"black_id"`
	Result         string  `json:"result"`
	WhiteEloBefore float64 `json:"white_elo_before"`
	BlackEloBefore float64 `json:"black_elo_before"`
	WhiteEloAfter  float64 `json:"white_elo_after"`
	BlackEloAfter  float64 `json:"black_elo_after"`
	PlayedAt       string  `json:"played_at"`
}

type Tournament struct {
	ID        int64  `json:"id"`
	Name      string `json:"name"`
	Date      string `json:"date"`
	CreatedAt string `json:"created_at"`
}

type TournamentResult struct {
	ID           int64   `json:"id"`
	TournamentID int64   `json:"tournament_id"`
	StudentID    int64   `json:"student_id"`
	StudentName  string  `json:"student_name,omitempty"`
	Result       string  `json:"result"`
	EloBefore    float64 `json:"elo_before"`
	EloAfter     float64 `json:"elo_after"`
}

type EloHistory struct {
	ID           int64   `json:"id"`
	StudentID    int64   `json:"student_id"`
	OldElo       float64 `json:"old_elo"`
	NewElo       float64 `json:"new_elo"`
	ChangeReason string  `json:"change_reason"`
	ReferenceID  int64   `json:"reference_id"`
	CreatedAt    string  `json:"created_at"`
}

var db *sql.DB

func expectedScore(ratingA, ratingB float64) float64 {
	return 1.0 / (1.0 + math.Pow(10, (ratingB-ratingA)/400.0))
}

func calculateNewRatings(ratingA, ratingB, scoreA float64) (float64, float64) {
	ea := expectedScore(ratingA, ratingB)
	eb := expectedScore(ratingB, ratingA)
	newA := ratingA + KFactor*(scoreA-ea)
	newB := ratingB + KFactor*((1.0-scoreA)-eb)
	return math.Round(newA*100) / 100, math.Round(newB*100) / 100
}

func tournamentBonus(placement string) float64 {
	switch placement {
	case "第1名":
		return 40
	case "第2名":
		return 25
	case "第3名":
		return 15
	case "参赛":
		return 5
	default:
		return 0
	}
}

func mathRound(v float64, places int) float64 {
	pow := 1.0
	for i := 0; i < places; i++ {
		pow *= 10
	}
	return float64(int64(v*pow+0.5)) / pow
}

func initDB(dbPath string) error {
	var err error
	db, err = sql.Open("sqlite3", dbPath)
	if err != nil {
		return err
	}
	schema := `
	CREATE TABLE IF NOT EXISTS students (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		nickname TEXT NOT NULL,
		elo REAL NOT NULL DEFAULT 1200,
		age_group TEXT NOT NULL CHECK(age_group IN ('少儿','青少年','成人','老年')),
		join_date TEXT NOT NULL,
		created_at DATETIME DEFAULT CURRENT_TIMESTAMP
	);
	CREATE TABLE IF NOT EXISTS matches (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		white_id INTEGER NOT NULL,
		black_id INTEGER NOT NULL,
		result TEXT NOT NULL CHECK(result IN ('white','black','draw')),
		white_elo_before REAL NOT NULL,
		black_elo_before REAL NOT NULL,
		white_elo_after REAL NOT NULL,
		black_elo_after REAL NOT NULL,
		played_at DATETIME DEFAULT CURRENT_TIMESTAMP,
		FOREIGN KEY (white_id) REFERENCES students(id),
		FOREIGN KEY (black_id) REFERENCES students(id)
	);
	CREATE TABLE IF NOT EXISTS tournaments (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		name TEXT NOT NULL,
		date TEXT NOT NULL,
		created_at DATETIME DEFAULT CURRENT_TIMESTAMP
	);
	CREATE TABLE IF NOT EXISTS tournament_results (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		tournament_id INTEGER NOT NULL,
		student_id INTEGER NOT NULL,
		result TEXT NOT NULL CHECK(result IN ('第1名','第2名','第3名','参赛')),
		elo_before REAL NOT NULL,
		elo_after REAL NOT NULL,
		FOREIGN KEY (tournament_id) REFERENCES tournaments(id),
		FOREIGN KEY (student_id) REFERENCES students(id)
	);
	CREATE TABLE IF NOT EXISTS elo_history (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		student_id INTEGER NOT NULL,
		old_elo REAL NOT NULL,
		new_elo REAL NOT NULL,
		change_reason TEXT NOT NULL,
		reference_id INTEGER NOT NULL,
		created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
		FOREIGN KEY (student_id) REFERENCES students(id)
	);
	`
	_, err = db.Exec(schema)
	if err != nil {
		return err
	}
	log.Println("数据库初始化完成")
	return nil
}

func createStudent(nickname, ageGroup, joinDate string) (*Student, error) {
	res, err := db.Exec("INSERT INTO students (nickname, elo, age_group, join_date) VALUES (?, 1200, ?, ?)", nickname, ageGroup, joinDate)
	if err != nil {
		return nil, err
	}
	id, _ := res.LastInsertId()
	return &Student{ID: id, Nickname: nickname, Elo: 1200, AgeGroup: ageGroup, JoinDate: joinDate}, nil
}

func getAllStudents() ([]Student, error) {
	rows, err := db.Query("SELECT id, nickname, elo, age_group, join_date FROM students ORDER BY elo DESC")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var students []Student
	for rows.Next() {
		var s Student
		if err := rows.Scan(&s.ID, &s.Nickname, &s.Elo, &s.AgeGroup, &s.JoinDate); err != nil {
			return nil, err
		}
		students = append(students, s)
	}
	return students, nil
}

func getStudentByID(id int64) (*Student, error) {
	var s Student
	err := db.QueryRow("SELECT id, nickname, elo, age_group, join_date FROM students WHERE id = ?", id).Scan(&s.ID, &s.Nickname, &s.Elo, &s.AgeGroup, &s.JoinDate)
	if err != nil {
		return nil, err
	}
	return &s, nil
}

func updateStudentElo(id int64, newElo float64) error {
	_, err := db.Exec("UPDATE students SET elo = ? WHERE id = ?", newElo, id)
	return err
}

func createMatch(whiteID, blackID int64, result string, whiteEloBefore, blackEloBefore, whiteEloAfter, blackEloAfter float64) (*Match, error) {
	res, err := db.Exec("INSERT INTO matches (white_id, black_id, result, white_elo_before, black_elo_before, white_elo_after, black_elo_after) VALUES (?, ?, ?, ?, ?, ?, ?)",
		whiteID, blackID, result, whiteEloBefore, blackEloBefore, whiteEloAfter, blackEloAfter)
	if err != nil {
		return nil, err
	}
	id, _ := res.LastInsertId()
	return &Match{ID: id, WhiteID: whiteID, BlackID: blackID, Result: result, WhiteEloBefore: whiteEloBefore, BlackEloBefore: blackEloBefore, WhiteEloAfter: whiteEloAfter, BlackEloAfter: blackEloAfter}, nil
}

func getAllMatches() ([]Match, error) {
	rows, err := db.Query("SELECT id, white_id, black_id, result, white_elo_before, black_elo_before, white_elo_after, black_elo_after, played_at FROM matches ORDER BY played_at DESC")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var matches []Match
	for rows.Next() {
		var m Match
		if err := rows.Scan(&m.ID, &m.WhiteID, &m.BlackID, &m.Result, &m.WhiteEloBefore, &m.BlackEloBefore, &m.WhiteEloAfter, &m.BlackEloAfter, &m.PlayedAt); err != nil {
			return nil, err
		}
		matches = append(matches, m)
	}
	return matches, nil
}

func createTournament(name, date string) (*Tournament, error) {
	res, err := db.Exec("INSERT INTO tournaments (name, date) VALUES (?, ?)", name, date)
	if err != nil {
		return nil, err
	}
	id, _ := res.LastInsertId()
	return &Tournament{ID: id, Name: name, Date: date}, nil
}

func getAllTournaments() ([]Tournament, error) {
	rows, err := db.Query("SELECT id, name, date, created_at FROM tournaments ORDER BY date DESC")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var tournaments []Tournament
	for rows.Next() {
		var t Tournament
		if err := rows.Scan(&t.ID, &t.Name, &t.Date, &t.CreatedAt); err != nil {
			return nil, err
		}
		tournaments = append(tournaments, t)
	}
	return tournaments, nil
}

func getTournamentByID(id int64) (*Tournament, error) {
	var t Tournament
	err := db.QueryRow("SELECT id, name, date, created_at FROM tournaments WHERE id = ?", id).Scan(&t.ID, &t.Name, &t.Date, &t.CreatedAt)
	if err != nil {
		return nil, err
	}
	return &t, nil
}

func createTournamentResult(tournamentID, studentID int64, result string, eloBefore, eloAfter float64) (*TournamentResult, error) {
	res, err := db.Exec("INSERT INTO tournament_results (tournament_id, student_id, result, elo_before, elo_after) VALUES (?, ?, ?, ?, ?)",
		tournamentID, studentID, result, eloBefore, eloAfter)
	if err != nil {
		return nil, err
	}
	id, _ := res.LastInsertId()
	return &TournamentResult{ID: id, TournamentID: tournamentID, StudentID: studentID, Result: result, EloBefore: eloBefore, EloAfter: eloAfter}, nil
}

func getTournamentResults(tournamentID int64) ([]TournamentResult, error) {
	rows, err := db.Query("SELECT tr.id, tr.tournament_id, tr.student_id, s.nickname, tr.result, tr.elo_before, tr.elo_after FROM tournament_results tr JOIN students s ON tr.student_id = s.id WHERE tr.tournament_id = ? ORDER BY tr.id", tournamentID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var results []TournamentResult
	for rows.Next() {
		var r TournamentResult
		if err := rows.Scan(&r.ID, &r.TournamentID, &r.StudentID, &r.StudentName, &r.Result, &r.EloBefore, &r.EloAfter); err != nil {
			return nil, err
		}
		results = append(results, r)
	}
	return results, nil
}

func addEloHistory(studentID int64, oldElo, newElo float64, reason string, referenceID int64) error {
	_, err := db.Exec("INSERT INTO elo_history (student_id, old_elo, new_elo, change_reason, reference_id) VALUES (?, ?, ?, ?, ?)",
		studentID, oldElo, newElo, reason, referenceID)
	return err
}

func getEloHistory(studentID int64) ([]EloHistory, error) {
	rows, err := db.Query("SELECT id, student_id, old_elo, new_elo, change_reason, reference_id, created_at FROM elo_history WHERE student_id = ? ORDER BY created_at ASC", studentID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var history []EloHistory
	for rows.Next() {
		var h EloHistory
		if err := rows.Scan(&h.ID, &h.StudentID, &h.OldElo, &h.NewElo, &h.ChangeReason, &h.ReferenceID, &h.CreatedAt); err != nil {
			return nil, err
		}
		history = append(history, h)
	}
	return history, nil
}

func jsonResp(w http.ResponseWriter, data interface{}) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(data)
}

func jsonError(w http.ResponseWriter, msg string, code int) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(map[string]string{"error": msg})
}

func handleCreateStudent(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Nickname string `json:"nickname"`
		AgeGroup string `json:"age_group"`
		JoinDate string `json:"join_date"`
	}
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		jsonError(w, "无效输入", http.StatusBadRequest)
		return
	}
	if input.Nickname == "" || input.AgeGroup == "" || input.JoinDate == "" {
		jsonError(w, "所有字段均为必填", http.StatusBadRequest)
		return
	}
	validGroups := map[string]bool{"少儿": true, "青少年": true, "成人": true, "老年": true}
	if !validGroups[input.AgeGroup] {
		jsonError(w, "无效年龄组", http.StatusBadRequest)
		return
	}
	student, err := createStudent(input.Nickname, input.AgeGroup, input.JoinDate)
	if err != nil {
		jsonError(w, err.Error(), http.StatusInternalServerError)
		return
	}
	jsonResp(w, student)
}

func handleGetStudents(w http.ResponseWriter, r *http.Request) {
	students, err := getAllStudents()
	if err != nil {
		jsonError(w, err.Error(), http.StatusInternalServerError)
		return
	}
	if students == nil {
		students = []Student{}
	}
	jsonResp(w, students)
}

func handleGetStudent(w http.ResponseWriter, r *http.Request, id int64) {
	student, err := getStudentByID(id)
	if err != nil {
		jsonError(w, "学员未找到", http.StatusNotFound)
		return
	}
	jsonResp(w, student)
}

func handleCreateMatch(w http.ResponseWriter, r *http.Request) {
	var input struct {
		WhiteID int64  `json:"white_id"`
		BlackID int64  `json:"black_id"`
		Result  string `json:"result"`
	}
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		jsonError(w, "无效输入", http.StatusBadRequest)
		return
	}
	if input.WhiteID == input.BlackID {
		jsonError(w, "白方和黑方不能是同一人", http.StatusBadRequest)
		return
	}
	validResults := map[string]bool{"white": true, "black": true, "draw": true}
	if !validResults[input.Result] {
		jsonError(w, "无效结果(white/black/draw)", http.StatusBadRequest)
		return
	}
	white, err := getStudentByID(input.WhiteID)
	if err != nil {
		jsonError(w, "白方学员未找到", http.StatusNotFound)
		return
	}
	black, err := getStudentByID(input.BlackID)
	if err != nil {
		jsonError(w, "黑方学员未找到", http.StatusNotFound)
		return
	}
	var scoreA float64
	switch input.Result {
	case "white":
		scoreA = 1.0
	case "black":
		scoreA = 0.0
	case "draw":
		scoreA = 0.5
	}
	newWhiteElo, newBlackElo := calculateNewRatings(white.Elo, black.Elo, scoreA)
	match, err := createMatch(white.ID, black.ID, input.Result, white.Elo, black.Elo, newWhiteElo, newBlackElo)
	if err != nil {
		jsonError(w, err.Error(), http.StatusInternalServerError)
		return
	}
	if err := updateStudentElo(white.ID, newWhiteElo); err != nil {
		jsonError(w, err.Error(), http.StatusInternalServerError)
		return
	}
	if err := updateStudentElo(black.ID, newBlackElo); err != nil {
		jsonError(w, err.Error(), http.StatusInternalServerError)
		return
	}
	addEloHistory(white.ID, white.Elo, newWhiteElo, "对局", match.ID)
	addEloHistory(black.ID, black.Elo, newBlackElo, "对局", match.ID)
	jsonResp(w, match)
}

func handleGetMatches(w http.ResponseWriter, r *http.Request) {
	matches, err := getAllMatches()
	if err != nil {
		jsonError(w, err.Error(), http.StatusInternalServerError)
		return
	}
	if matches == nil {
		matches = []Match{}
	}
	jsonResp(w, matches)
}

func handleCreateTournament(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Name string `json:"name"`
		Date string `json:"date"`
	}
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		jsonError(w, "无效输入", http.StatusBadRequest)
		return
	}
	if input.Name == "" || input.Date == "" {
		jsonError(w, "所有字段均为必填", http.StatusBadRequest)
		return
	}
	tournament, err := createTournament(input.Name, input.Date)
	if err != nil {
		jsonError(w, err.Error(), http.StatusInternalServerError)
		return
	}
	jsonResp(w, tournament)
}

func handleGetTournaments(w http.ResponseWriter, r *http.Request) {
	tournaments, err := getAllTournaments()
	if err != nil {
		jsonError(w, err.Error(), http.StatusInternalServerError)
		return
	}
	if tournaments == nil {
		tournaments = []Tournament{}
	}
	jsonResp(w, tournaments)
}

func handleGetTournament(w http.ResponseWriter, r *http.Request, id int64) {
	tournament, err := getTournamentByID(id)
	if err != nil {
		jsonError(w, "赛事未找到", http.StatusNotFound)
		return
	}
	results, err := getTournamentResults(id)
	if err != nil {
		jsonError(w, err.Error(), http.StatusInternalServerError)
		return
	}
	if results == nil {
		results = []TournamentResult{}
	}
	jsonResp(w, map[string]interface{}{
		"tournament": tournament,
		"results":    results,
	})
}

func handleAddTournamentResult(w http.ResponseWriter, r *http.Request, tournamentID int64) {
	var input struct {
		StudentID int64  `json:"student_id"`
		Result    string `json:"result"`
	}
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		jsonError(w, "无效输入", http.StatusBadRequest)
		return
	}
	validResults := map[string]bool{"第1名": true, "第2名": true, "第3名": true, "参赛": true}
	if !validResults[input.Result] {
		jsonError(w, "无效成绩", http.StatusBadRequest)
		return
	}
	student, err := getStudentByID(input.StudentID)
	if err != nil {
		jsonError(w, "学员未找到", http.StatusNotFound)
		return
	}
	_, err = getTournamentByID(tournamentID)
	if err != nil {
		jsonError(w, "赛事未找到", http.StatusNotFound)
		return
	}
	bonus := tournamentBonus(input.Result)
	newElo := mathRound(student.Elo+bonus, 2)
	result, err := createTournamentResult(tournamentID, student.ID, input.Result, student.Elo, newElo)
	if err != nil {
		jsonError(w, err.Error(), http.StatusInternalServerError)
		return
	}
	if err := updateStudentElo(student.ID, newElo); err != nil {
		jsonError(w, err.Error(), http.StatusInternalServerError)
		return
	}
	addEloHistory(student.ID, student.Elo, newElo, "赛事-"+input.Result, tournamentID)
	jsonResp(w, result)
}

func handleGetLeaderboard(w http.ResponseWriter, r *http.Request) {
	students, err := getAllStudents()
	if err != nil {
		jsonError(w, err.Error(), http.StatusInternalServerError)
		return
	}
	if students == nil {
		students = []Student{}
	}
	jsonResp(w, students)
}

func handleGetEloHistory(w http.ResponseWriter, r *http.Request, id int64) {
	history, err := getEloHistory(id)
	if err != nil {
		jsonError(w, err.Error(), http.StatusInternalServerError)
		return
	}
	if history == nil {
		history = []EloHistory{}
	}
	jsonResp(w, history)
}

func registerRoutes(mux *http.ServeMux) {
	mux.HandleFunc("/api/students", func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			handleGetStudents(w, r)
		case http.MethodPost:
			handleCreateStudent(w, r)
		default:
			jsonError(w, "Method not allowed", http.StatusMethodNotAllowed)
		}
	})

	mux.HandleFunc("/api/students/", func(w http.ResponseWriter, r *http.Request) {
		path := r.URL.Path[len("/api/students/"):]
		if path == "" {
			jsonError(w, "需要学员ID", http.StatusBadRequest)
			return
		}
		parts := strings.Split(path, "/")
		id, err := strconv.ParseInt(parts[0], 10, 64)
		if err != nil {
			jsonError(w, "无效学员ID", http.StatusBadRequest)
			return
		}
		if len(parts) == 1 {
			if r.Method == http.MethodGet {
				handleGetStudent(w, r, id)
			} else {
				jsonError(w, "Method not allowed", http.StatusMethodNotAllowed)
			}
			return
		}
		if len(parts) == 2 && parts[1] == "elo-history" {
			if r.Method == http.MethodGet {
				handleGetEloHistory(w, r, id)
			} else {
				jsonError(w, "Method not allowed", http.StatusMethodNotAllowed)
			}
			return
		}
		jsonError(w, "Not found", http.StatusNotFound)
	})

	mux.HandleFunc("/api/matches", func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			handleGetMatches(w, r)
		case http.MethodPost:
			handleCreateMatch(w, r)
		default:
			jsonError(w, "Method not allowed", http.StatusMethodNotAllowed)
		}
	})

	mux.HandleFunc("/api/tournaments", func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			handleGetTournaments(w, r)
		case http.MethodPost:
			handleCreateTournament(w, r)
		default:
			jsonError(w, "Method not allowed", http.StatusMethodNotAllowed)
		}
	})

	mux.HandleFunc("/api/tournaments/", func(w http.ResponseWriter, r *http.Request) {
		path := r.URL.Path[len("/api/tournaments/"):]
		if path == "" {
			jsonError(w, "需要赛事ID", http.StatusBadRequest)
			return
		}
		parts := strings.Split(path, "/")
		id, err := strconv.ParseInt(parts[0], 10, 64)
		if err != nil {
			jsonError(w, "无效赛事ID", http.StatusBadRequest)
			return
		}
		if len(parts) == 1 {
			if r.Method == http.MethodGet {
				handleGetTournament(w, r, id)
			} else {
				jsonError(w, "Method not allowed", http.StatusMethodNotAllowed)
			}
			return
		}
		if len(parts) == 2 && parts[1] == "results" {
			if r.Method == http.MethodPost {
				handleAddTournamentResult(w, r, id)
			} else {
				jsonError(w, "Method not allowed", http.StatusMethodNotAllowed)
			}
			return
		}
		jsonError(w, "Not found", http.StatusNotFound)
	})

	mux.HandleFunc("/api/leaderboard", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			jsonError(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}
		handleGetLeaderboard(w, r)
	})
}

func main() {
	port := flag.Int("port", 5800, "server port")
	flag.Parse()

	if err := initDB("chess_academy.db"); err != nil {
		log.Fatal("数据库初始化失败:", err)
	}

	mux := http.NewServeMux()
	registerRoutes(mux)
	mux.Handle("/", http.FileServer(http.Dir("static")))

	addr := fmt.Sprintf(":%d", *port)
	log.Printf("国际象棋道馆管理工具已启动: http://localhost%s", addr)
	if err := http.ListenAndServe(addr, mux); err != nil {
		log.Fatal("服务启动失败:", err)
	}
}
