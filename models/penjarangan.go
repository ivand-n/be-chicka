package models

import (
	"database/sql"
	"encoding/json"
	"net/http"

	"github.com/gorilla/mux"
)

type Penjarangan struct {
	ID       int     `json:"id"`
	Date     string  `json:"date"`
	No       int     `json:"no"`
	Nama     string  `json:"nama"`
	Ekor     int     `json:"ekor"`
	Kg       float64 `json:"kg"`
	Bw       float64 `json:"bw"`
	Umur     float64 `json:"umur"`
	Rerata   float64 `json:"rerata"`
	Idlantai int     `json:"id_lantai"`
}
type latestMonitState struct {
    ID       int
    Umur     int
    SisaAyam int
    BbEkor   float64
    Dh       float64
    Fcr      float64
    CumPakan int
    Konsumsi int
}

func GetPenjarangan(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		vars := mux.Vars(r)
		id_lantai := vars["id_lantai"]
		if id_lantai == "" {
			http.Error(w, "Lantai ID cannot be empty", http.StatusBadRequest)
			return
		}
		var penjarangan Penjarangan
		query := `SELECT * FROM penjarangan WHERE id_lantai = ?`
		err := db.QueryRow(query, id_lantai).Scan(
			&penjarangan.ID,
			&penjarangan.Date,
			&penjarangan.No,
			&penjarangan.Nama,
			&penjarangan.Ekor,
			&penjarangan.Kg,
			&penjarangan.Bw,
			&penjarangan.Umur,
			&penjarangan.Rerata,
			&penjarangan.Idlantai,
		)
		if err == sql.ErrNoRows {
			http.Error(w, "Penjarangan not found", http.StatusNotFound)
			return
		}
		if err != nil {
			http.Error(w, "Failed to retrieve Penjarangan: "+err.Error(), http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(penjarangan)
	}
}

func GetPenjaranganById(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		vars := mux.Vars(r)
		id := vars["id"]
		if id == "" {
			http.Error(w, "Penjarangan ID cannot be empty", http.StatusBadRequest)
			return
		}
		var penjarangan Penjarangan
		query := `SELECT * FROM penjarangan WHERE id = ?`
		err := db.QueryRow(query, id).Scan(
			&penjarangan.ID,
			&penjarangan.Date,
			&penjarangan.No,
			&penjarangan.Nama,
			&penjarangan.Ekor,
			&penjarangan.Kg,
			&penjarangan.Bw,
			&penjarangan.Umur,
			&penjarangan.Rerata,
			&penjarangan.Idlantai,
		)
		if err == sql.ErrNoRows {
			http.Error(w, "Penjarangan not found", http.StatusNotFound)
			return
		}
		if err != nil {
			http.Error(w, "Failed to retrieve Penjarangan: "+err.Error(), http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(penjarangan)
	}
}


func UpdatePenjarangan(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		vars := mux.Vars(r)
		id := vars["id"]
		if id == "" {
			http.Error(w, "Penjarangan ID cannot be empty", http.StatusBadRequest)
			return
		}

		var penjarangan Penjarangan
		if err := json.NewDecoder(r.Body).Decode(&penjarangan); err != nil {
			http.Error(w, "Invalid request payload: "+err.Error(), http.StatusBadRequest)
			return
		}

		penjarangan.Kg = float64(penjarangan.Ekor) * float64(penjarangan.Bw)

		// Update data penjarangan (set rerata = 0 sementara)
		query := `UPDATE penjarangan SET no = ?, nama = ?, ekor = ?, kg = ?, bw = ?, umur = ?, rerata = ?, id_lantai = ? WHERE id = ?`
		_, err := db.Exec(query, penjarangan.No, penjarangan.Nama, penjarangan.Ekor, penjarangan.Kg, penjarangan.Bw, penjarangan.Umur, 0, penjarangan.Idlantai, id)
		if err != nil {
			http.Error(w, "Failed to update Penjarangan: "+err.Error(), http.StatusInternalServerError)
			return
		}

		// Hitung rerata baru untuk seluruh baris pada id_lantai terkait, urutkan ASC (misal berdasarkan id)
		rows, err := db.Query("SELECT id, umur, ekor FROM penjarangan WHERE id_lantai = ? ORDER BY id ASC", penjarangan.Idlantai)
		if err != nil {
			http.Error(w, "Failed to calculate rerata: "+err.Error(), http.StatusInternalServerError)
			return
		}
		defer rows.Close()

		type rowData struct {
			ID   int
			Umur float64
			Ekor int
		}
		var allRows []rowData
		for rows.Next() {
			var r rowData
			if err := rows.Scan(&r.ID, &r.Umur, &r.Ekor); err != nil {
				http.Error(w, "Failed to scan for rerata: "+err.Error(), http.StatusInternalServerError)
				return
			}
			allRows = append(allRows, r)
		}

		// Hitung rerata kumulatif dan update setiap baris
		var totalUmurEkor float64
		var totalEkor int
		var rerata float64
		for _, r := range allRows {
			totalUmurEkor += r.Umur * float64(r.Ekor)
			totalEkor += r.Ekor
			if totalEkor > 0 {
				rerata = totalUmurEkor / float64(totalEkor)
			}
			_, err = db.Exec("UPDATE penjarangan SET rerata = ? WHERE id = ?", rerata, r.ID)
			if err != nil {
				http.Error(w, "Failed to update rerata: "+err.Error(), http.StatusInternalServerError)
				return
			}
		}

		penjarangan.Rerata = rerata
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(penjarangan)

		// Setelah create/update/delete penjarangan atau update culing/mati monit

		// 1. Ambil populasi awal
		var populasiAwal int
		err = db.QueryRow("SELECT populasi FROM lantai WHERE id_lantai = ?", penjarangan.Idlantai).Scan(&populasiAwal)
		if err != nil {
			http.Error(w, "Failed to get populasi awal: "+err.Error(), http.StatusInternalServerError)
			return
		}

		// 2. Ambil semua penjarangan
		type Penj struct {
			Umur float64
			Ekor int
		}
		var penjs []Penj
		rowsPenj, err := db.Query("SELECT umur, ekor FROM penjarangan WHERE id_lantai = ? ORDER BY umur ASC", penjarangan.Idlantai)
		if err != nil {
			http.Error(w, "Failed to get penjarangan: "+err.Error(), http.StatusInternalServerError)
			return
		}
		defer rowsPenj.Close()
		for rowsPenj.Next() {
			var p Penj
			if err := rowsPenj.Scan(&p.Umur, &p.Ekor); err != nil {
				http.Error(w, "Failed to scan penjarangan: "+err.Error(), http.StatusInternalServerError)
				return
			}
			penjs = append(penjs, p)
		}

		// 3. Loop monit dan update sisa ayam
		rowsMonit, err := db.Query("SELECT id_monit, umur, culing, mati FROM monit WHERE id_lantai = ? ORDER BY umur DESC", penjarangan.Idlantai)
		if err != nil {
			http.Error(w, "Failed to get monit: "+err.Error(), http.StatusInternalServerError)
			return
		}
		defer rowsMonit.Close()

		for rowsMonit.Next() {
			var id int
			var umur float64
			var culing, mati int
			if err := rowsMonit.Scan(&id, &umur, &culing, &mati); err != nil {
				http.Error(w, "Failed to scan monit: "+err.Error(), http.StatusInternalServerError)
				return
			}

			// Hitung total penjarangan sampai umur monit ini
			totalPenjarangan := 0
			for _, p := range penjs {
				if p.Umur <= umur {
					totalPenjarangan += p.Ekor
				} else {
					break
				}
			}

			// Hitung total culing dan mati sampai umur monit ini
			// (Jika ingin kumulatif, perlu query/loop sebelumnya, atau simpan totalCuling/totalMati kumulatif)
			// Jika culing/mati hanya pada baris ini, gunakan:
			sisaAyam := populasiAwal - totalPenjarangan - culing - mati

			_, err = db.Exec("UPDATE monit SET sisa_ayam = ? WHERE id_monit = ?", sisaAyam, id)
			if err != nil {
				http.Error(w, "Failed to update sisa_ayam monit: "+err.Error(), http.StatusInternalServerError)
				return
			}
		}

		// update ip di monitoring
		rowsMonit, err = db.Query("SELECT id_monit, bb_ekor, dh, fcr FROM monit WHERE id_lantai = ? ORDER BY umur DESC", penjarangan.Idlantai)
		if err != nil {
			http.Error(w, "Failed to get monit: "+err.Error(), http.StatusInternalServerError)
			return
		}
		defer rowsMonit.Close()
		
		for rowsMonit.Next() {
			var id int
			var bbEkor, dh, fcr float64
			if err := rowsMonit.Scan(&id, &bbEkor, &dh, &fcr); err != nil {
				http.Error(w, "Failed to scan monit: "+err.Error(), http.StatusInternalServerError)
				return
			}

			ip := (float32(bbEkor) / 1000) * float32(dh) / (float32(fcr) * float32(rerata)) * 100
			// Update IP di monitoring
			_, err = db.Exec("UPDATE monit SET ip = ? WHERE id_monit = ?", ip, id)
			if err != nil {
				http.Error(w, "Failed to update IP in monit: "+err.Error(), http.StatusInternalServerError)
				return
			}
		}
	}
}

func CreatePenjarangan(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var penjarangan Penjarangan
		if err := json.NewDecoder(r.Body).Decode(&penjarangan); err != nil {
			http.Error(w, "Invalid request payload: "+err.Error(), http.StatusBadRequest)
			return
		}

		penjarangan.Kg = float64(penjarangan.Ekor) * float64(penjarangan.Bw) / 1000

		// Insert data baru
		query := `INSERT INTO penjarangan (no, nama, ekor, kg, bw, umur, rerata, id_lantai) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`
		result, err := db.Exec(query, penjarangan.No, penjarangan.Nama, penjarangan.Ekor, penjarangan.Kg, penjarangan.Bw, penjarangan.Umur, 0, penjarangan.Idlantai)
		if err != nil {
			http.Error(w, "Failed to create Penjarangan: "+err.Error(), http.StatusInternalServerError)
			return
		}

		id, err := result.LastInsertId()
		if err != nil {
			http.Error(w, "Failed to retrieve last insert ID: "+err.Error(), http.StatusInternalServerError)
			return
		}
		penjarangan.ID = int(id)

		// Hitung rerata untuk id_lantai terkait
		rows, err := db.Query("SELECT umur, ekor, kg FROM penjarangan WHERE id_lantai = ?", penjarangan.Idlantai)
		if err != nil {
			http.Error(w, "Failed to calculate rerata: "+err.Error(), http.StatusInternalServerError)
			return
		}
		defer rows.Close()

		var totalUmurEkor, totalkg float64
		var totalEkor int
		for rows.Next() {
			var umur, kg float64
			var ekor int
			if err := rows.Scan(&umur, &ekor, &kg); err != nil {
				http.Error(w, "Failed to scan for rerata: "+err.Error(), http.StatusInternalServerError)
				return
			}
			totalUmurEkor += umur * float64(ekor)
			totalEkor += ekor
			totalkg += kg
		}
		monitrow, err := db.Query("SELECT id_monit, umur, sisa_ayam, konsumsi, bb_ekor, cum_pakan, dh from monit where id_lantai = ? ORDER BY umur DESC limit 1", penjarangan.Idlantai)
		if err != nil {
			http.Error(w, "Failed to get latest monit: "+err.Error(), http.StatusInternalServerError)
			return
		}
		defer monitrow.Close()
		var umur, idMonit, sisaAyam, konsumsi int
		var bbEkor, cumPakan, dh float64

		if monitrow.Next() {
			if err := monitrow.Scan(&idMonit, &umur, &sisaAyam, &konsumsi, &bbEkor, &cumPakan, &dh); err != nil {
				http.Error(w, "Failed to scan latest monit: "+err.Error(), http.StatusInternalServerError)
				return
			}
		}

		var rerata float64
		sisaAyam = sisaAyam - penjarangan.Ekor
		if totalEkor > 0 {
			rerata = (totalUmurEkor + (float64(sisaAyam)*float64(umur))) / (float64(totalEkor) + float64(sisaAyam))
		}

		
		feedintake := float64(konsumsi) / float64(sisaAyam) * 1000
		feedintakekumulatif := cumPakan / float64(sisaAyam) * 1000
		tonase := (bbEkor / 1000) * float64(sisaAyam) + totalkg
		fcr := cumPakan / tonase
		
		reratakg := tonase / (float64(sisaAyam)+float64(totalEkor))
		ipterbaru := reratakg * dh / (fcr * rerata) * 100
		
		// Update rerata pada record yang baru di-insert
		_, err = db.Exec("UPDATE rerata SET rerataumur = ?, reratabb = ? WHERE id_monit = ?", rerata, reratakg, idMonit)
		if err != nil {
			http.Error(w, "Failed to update rerata: "+err.Error(), http.StatusInternalServerError)
			return
		}
		var tonaseawal float64
		row, err := db.Query("select tonase from monit where id_lantai = ? order by id_monit asc limit 1", penjarangan.Idlantai)
		if err != nil {
			http.Error(w, "Failed to get tonaseawal: "+err.Error(), http.StatusInternalServerError)
			return
		}
		defer row.Close()

		if row.Next() {
			if err := row.Scan(&tonaseawal); err != nil {
				http.Error(w, "Failed to scan tonaseawal: "+err.Error(), http.StatusInternalServerError)
				return
			}
		}

		ep := (tonase - tonaseawal) / float64(cumPakan) * 100
		_, err = db.Exec("UPDATE monit SET sisa_ayam =?, gr_ekor_hari =?, cum_kons_pakan =?, tonase =?, fcr =?, ip =?, ep =? WHERE id_monit =?", sisaAyam, feedintake, feedintakekumulatif, tonase, fcr, ipterbaru, ep, idMonit)
		if err != nil {
			http.Error(w, "Failed to update sisa ayam and IP in monit: "+err.Error(), http.StatusInternalServerError)
			return
		}

		_, err = db.Exec("UPDATE penjarangan SET reratakg = ? WHERE id_lantai = ?", reratakg, penjarangan.Idlantai)
		if err != nil {
			http.Error(w, "Failed to update reratakg: "+err.Error(), http.StatusInternalServerError)
			return
		}

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(penjarangan)
	}
}

func DeletePenjarangan(db *sql.DB) http.HandlerFunc {
    return func(w http.ResponseWriter, r *http.Request) {
        vars := mux.Vars(r)
        id := vars["id"]
        if id == "" {
            http.Error(w, "Penjarangan ID cannot be empty", http.StatusBadRequest)
            return
        }

        // 1. Ambil data penjarangan yang akan dihapus SEBELUM delete
        var idLantai int
        var ekor int
        var umurDihapus float64
        var kgDihapus float64
        err := db.QueryRow("SELECT id_lantai, ekor, umur, kg FROM penjarangan WHERE id = ?", id).Scan(&idLantai, &ekor, &umurDihapus, &kgDihapus)
        if err != nil {
            if err == sql.ErrNoRows {
                http.Error(w, "Penjarangan not found", http.StatusNotFound)
                return
            }
            http.Error(w, "Failed to get penjarangan: "+err.Error(), http.StatusInternalServerError)
            return
        }

        // 2. Hapus penjarangan
        _, err = db.Exec("DELETE FROM penjarangan WHERE id = ?", id)
        if err != nil {
            http.Error(w, "Failed to delete penjarangan: "+err.Error(), http.StatusInternalServerError)
            return
        }

        // 3. Ambil monit terakhir
        var idMonit, sisaAyam, konsumsi int
        var bbEkor, cumPakan, dh, fcr float64
        var umurMonit int
        err = db.QueryRow(`
            SELECT id_monit, umur, sisa_ayam, konsumsi, bb_ekor, cum_pakan, dh, fcr
            FROM monit 
            WHERE id_lantai = ? 
            ORDER BY umur DESC, id_monit DESC 
            LIMIT 1
        `, idLantai).Scan(&idMonit, &umurMonit, &sisaAyam, &konsumsi, &bbEkor, &cumPakan, &dh, &fcr)
        if err != nil {
            http.Error(w, "Failed to get latest monit: "+err.Error(), http.StatusInternalServerError)
            return
        }

        // 4. Hitung ulang dengan penjarangan yang dihapus
        // Tambahkan kembali ekor yang dihapus
        sisaAyamBaru := sisaAyam + ekor
        if sisaAyamBaru < 0 {
            sisaAyamBaru = 0
        }

        // 5. Ambil semua penjarangan SETELAH delete untuk kalkulasi
        var totalumurekor, totalbb float64
        var totalekor int
        rowsPenj, err := db.Query(`
            SELECT umur, ekor, kg 
            FROM penjarangan 
            WHERE id_lantai = ? 
            ORDER BY umur ASC, id ASC
        `, idLantai)
        if err != nil {
            http.Error(w, "Failed to get penjarangan: "+err.Error(), http.StatusInternalServerError)
            return
        }
        defer rowsPenj.Close()

        for rowsPenj.Next() {
            var umur float64
            var e int
            var kg float64
            if err := rowsPenj.Scan(&umur, &e, &kg); err != nil {
                http.Error(w, "Failed to scan penjarangan: "+err.Error(), http.StatusInternalServerError)
                return
            }
            totalumurekor += umur * float64(e)
            totalekor += e
            totalbb += kg
        }

        // 6. Hitung rerata umur SETELAH penjarangan dihapus (SAMA seperti CreateData)
        var rerataUmur float64
        var reratakg float64
        if totalekor > 0 {
            rerataUmur = ((float64(umurMonit)*float64(sisaAyamBaru)) + totalumurekor) / (float64(sisaAyamBaru) + float64(totalekor))
            reratakg = (bbEkor / 1000 * float64(sisaAyamBaru) + totalbb) / (float64(sisaAyamBaru) + float64(totalekor))
        }

		// perbarui rerata
		_, err = db.Exec("UPDATE rerata SET rerataumur = ?, reratabb = ? WHERE id_monit = ?", rerataUmur, reratakg, idMonit)
		if err != nil {
			http.Error(w, "Failed to update rerata: "+err.Error(), http.StatusInternalServerError)	
			return
		}

        // 7. Ambil populasi awal
        var populasi int
        err = db.QueryRow("SELECT populasi FROM lantai WHERE id_lantai = ?", idLantai).Scan(&populasi)
        if err != nil {
            http.Error(w, "Failed to get populasi: "+err.Error(), http.StatusInternalServerError)
            return
        }

        // 8. Hitung total penjarangan setelah delete
        var totalEkorPenj int
        err = db.QueryRow(`
            SELECT COALESCE(SUM(ekor), 0)
            FROM penjarangan
            WHERE id_lantai = ?
        `, idLantai).Scan(&totalEkorPenj)
        if err != nil {
            http.Error(w, "Failed to get total penjarangan: "+err.Error(), http.StatusInternalServerError)
            return
        }

        // 9. Hitung kumulatif mati & culing hingga umur monit terakhir
        var cumMati, cumCuling int
        err = db.QueryRow(`
            SELECT COALESCE(SUM(mati), 0), COALESCE(SUM(culing), 0)
            FROM monit
            WHERE id_lantai = ? AND umur <= ?
        `, idLantai, umurMonit).Scan(&cumMati, &cumCuling)
        if err != nil {
            http.Error(w, "Failed to get cumulative mati/culing: "+err.Error(), http.StatusInternalServerError)
            return
        }

        // 10. Update DH (SAMA SEPERTI CreateData)
        dhBaru := float64(sisaAyamBaru+totalEkorPenj) / float64(populasi) * 100
        if dhBaru > 100 {
            dhBaru = 100
        }

        // 11. Feed intake (konsumsi per ekor per hari) - SAMA seperti CreateData
        feedintake := float64(konsumsi) / float64(sisaAyamBaru) * 1000

        // 12. Cumulative consumption per ekor - SAMA seperti CreateData
        feedintakekumulatif := cumPakan / float64(sisaAyamBaru) * 1000

        // 13. Ambil tonase awal (SAMA seperti CreateData)
        var tonaseawal float64
        rowsTonase, err := db.Query("SELECT tonase FROM monit WHERE id_lantai = ? ORDER BY id_monit ASC LIMIT 2", idLantai)
        if err != nil {
            http.Error(w, "Failed to get tonase awal: "+err.Error(), http.StatusInternalServerError)
            return
        }
        defer rowsTonase.Close()

        found := false
        if rowsTonase.Next() {
            if err := rowsTonase.Scan(&tonaseawal); err != nil {
                tonaseawal = 0
            }
            found = true
        }
        if tonaseawal == 0 && rowsTonase.Next() {
            if err := rowsTonase.Scan(&tonaseawal); err != nil {
                tonaseawal = 0
            }
        }
        if !found {
            tonaseawal = 0
        }

        // 14. Hitung tonase - SAMA seperti CreateData
        var tonase float64
        if totalekor > 0 {
            tonase = (bbEkor / 1000) * float64(sisaAyamBaru) + totalbb
        } else {
            tonase = (bbEkor / 1000) * float64(sisaAyamBaru)
        }

        // 15. Hitung FCR - SAMA seperti CreateData
        var fcrBaru float64
        if tonase > 0 {
            fcrBaru = cumPakan / tonase
        }

        // 16. Hitung IP - SAMA seperti CreateData
        var ipBaru float64
        if fcrBaru > 0 {
            if totalekor > 0 && rerataUmur > 0 {
                ipBaru = reratakg * dhBaru / (fcrBaru * rerataUmur) * 100
            } else if umurMonit > 0 {
                ipBaru = (bbEkor / 1000) * dhBaru / (fcrBaru * float64(umurMonit)) * 100
            }
        }

        // 17. Hitung EP - SAMA seperti CreateData
        var epBaru float64
        if tonaseawal > 0 && cumPakan > 0 {
            epBaru = (tonase - tonaseawal) / cumPakan * 100
        }

        // 18. Update monit terakhir dengan nilai yang dihitung
        _, err = db.Exec(`
            UPDATE monit 
            SET sisa_ayam = ?, 
                dh = ?,
                gr_ekor_hari = ?, 
                cum_kons_pakan = ?, 
                tonase = ?, 
                fcr = ?, 
                ip = ?, 
                ep = ? 
            WHERE id_monit = ? AND id_lantai = ?
        `, sisaAyamBaru, dhBaru, feedintake, feedintakekumulatif, tonase, fcrBaru, ipBaru, epBaru, idMonit, idLantai)
        if err != nil {
            http.Error(w, "Failed to update monit: "+err.Error(), http.StatusInternalServerError)
            return
        }

        // 19. Return response dengan nilai yang diupdate
        w.Header().Set("Content-Type", "application/json")
        json.NewEncoder(w).Encode(map[string]interface{}{
            "message":              "Penjarangan deleted successfully",
            "sisa_ayam":            sisaAyamBaru,
            "dh":                   dhBaru,
            "tonase":               tonase,
            "fcr":                  fcrBaru,
            "ip":                   ipBaru,
            "ep":                   epBaru,
            "rerata_umur":          rerataUmur,
            "rerata_kg":            reratakg,
            "gr_ekor_hari":         feedintake,
            "cum_kons_pakan":       feedintakekumulatif,
        })
    }
}