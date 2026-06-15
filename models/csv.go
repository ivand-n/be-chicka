package models

import (
	"api/middleware"
	"database/sql"
	"encoding/csv"
	"fmt"
	"net/http"
	"strconv"

	"github.com/gorilla/mux"
)

func GenerateMonitoringConclusion(db *sql.DB, idLantai string) (map[string]interface{}, error) {
    var totalMati, totalCuling, minBB, maxBB int
    var avgDeplesi, avgDH, avgFCR, avgIP float64
    var countRecords int

    err := db.QueryRow(`
        SELECT 
            COUNT(*) as count,
            SUM(CAST(mati AS DECIMAL)) as total_mati,
            SUM(CAST(culing AS DECIMAL)) as total_culing,
            MIN(CAST(bb_ekor AS DECIMAL)) as min_bb,
            MAX(CAST(bb_ekor AS DECIMAL)) as max_bb,
            AVG(CAST(deplesi_persen AS DECIMAL)) as avg_deplesi,
            AVG(CAST(dh AS DECIMAL)) as avg_dh,
            AVG(CAST(fcr AS DECIMAL)) as avg_fcr,
            AVG(CAST(ip AS DECIMAL)) as avg_ip
        FROM monit WHERE id_lantai = ?
    `, idLantai).Scan(&countRecords, &totalMati, &totalCuling, &minBB, &maxBB, &avgDeplesi, &avgDH, &avgFCR, &avgIP)

    if err != nil {
        return nil, err
    }

    conclusion := map[string]interface{}{
        "total_records":  countRecords,
        "total_mati":     totalMati,
        "total_culing":   totalCuling,
        "min_bb":         minBB,
        "max_bb":         maxBB,
        "avg_deplesi":    avgDeplesi,
        "avg_dh":         avgDH,
        "avg_fcr":        avgFCR,
        "avg_ip":         avgIP,
    }

    return conclusion, nil
}

func ExportKandangCSV(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		_, err := middleware.ValidateTokenFromQuery(r)
		if err != nil {
			http.Error(w, "Unauthorized", http.StatusUnauthorized)
			return
		}

		vars := mux.Vars(r)
		id_kandang := vars["id_kandang"]

		// Query info kandang
		var nama, alamat string
		var tingkat, kapasitas int
		var status bool
		err = db.QueryRow(`SELECT nama, tingkat, kapasitas, alamat, status FROM kandang WHERE id = ?`, id_kandang).
			Scan(&nama, &tingkat, &kapasitas, &alamat, &status)
		if err != nil {
			http.Error(w, "Kandang tidak ditemukan", http.StatusNotFound)
			return
		}

		// Set header untuk download CSV
		w.Header().Set("Content-Type", "text/csv")
		w.Header().Set("Content-Disposition", "attachment;filename=kandang_"+id_kandang+".csv")

		writer := csv.NewWriter(w)
		defer writer.Flush()

		writer.Write([]string{"LAPORAN MONITORING AYAM BROILER"})
		writer.Write([]string{"Data Kandang"})
		writer.Write([]string{"Nama", "Tingkat", "Kapasitas", "Alamat", "Status"})
		writer.Write([]string{nama, strconv.Itoa(tingkat), strconv.Itoa(kapasitas), alamat, strconv.FormatBool(status)})
		writer.Write([]string{}) // Baris kosong

		// Query seluruh lantai
		lantaiRows, err := db.Query(`SELECT id_lantai, no_lantai, jenisdoc, populasi, tgl_masuk FROM lantai WHERE id_kandang = ? ORDER BY no_lantai ASC`, id_kandang)
		if err != nil {
			http.Error(w, "Gagal mengambil data lantai", http.StatusInternalServerError)
			return
		}
		defer lantaiRows.Close()

		for lantaiRows.Next() {
			var idLantai, noLantai, jenisDoc, tglMasuk string
			var populasi int
			err := lantaiRows.Scan(&idLantai, &noLantai, &jenisDoc, &populasi, &tglMasuk)
			if err != nil {
				continue
			}
			// Info lantai
			writer.Write([]string{"Data Lantai"})
			writer.Write([]string{"No Lantai", "Jenis DOC", "Populasi", "Tanggal Masuk"})
			writer.Write([]string{noLantai, jenisDoc, strconv.Itoa(populasi), tglMasuk})
			writer.Write([]string{}) // Baris kosong

			// Tulis data OVK
			writer.Write([]string{"Data OVK"})
			writer.Write([]string{"Tanggal", "Nama", "Jenis", "Dosis", "Satuan"})
			rowsOvk, err := db.Query(`SELECT date, nama, jenis, dosis, jenis_dosis FROM ovk WHERE id_lantai = ? ORDER BY date ASC`, idLantai)
			if err == nil {
				defer rowsOvk.Close()
				for rowsOvk.Next() {
					var date, namaOvk, jenis, jenis_lantai string
					var dosis int
					err := rowsOvk.Scan(&date, &namaOvk, &jenis, &dosis, &jenis_lantai)
					if err == nil {
						writer.Write([]string{date, namaOvk, jenis, strconv.Itoa(dosis), jenis_lantai})
					}
				}
			}
			writer.Write([]string{}) // Baris kosong

			// Data Penjarangan
			writer.Write([]string{"Data Penjarangan"})
			writer.Write([]string{"No DO", "Tanggal", "Nama Pembeli", "Ekor", "Kg", "BW", "Umur", "Umur Rata Rata"})
			rowsPenjarangan, err := db.Query(`SELECT no, date, nama, ekor, kg, bw, umur, rerata FROM penjarangan WHERE id_lantai = ? ORDER BY date ASC`, idLantai)
			if err == nil {
				defer rowsPenjarangan.Close()
				for rowsPenjarangan.Next() {
					var noDo, date, nama, ekor, kg, bw, umur, rerata string
					err := rowsPenjarangan.Scan(&noDo, &date, &nama, &ekor, &kg, &bw, &umur, &rerata)
					if err == nil {
						writer.Write([]string{noDo, date, nama, ekor, kg, bw, umur, rerata})
					}
				}
			}
			writer.Write([]string{}) // Baris kosong

			// Data monitoring untuk lantai ini
			writer.Write([]string{"Data Monitoring Lantai " + noLantai})
			writer.Write([]string{"Umur", "Mati", "Culing", "Konsumsi", "BB/Ekor", "Sisa Ayam", "Deplesi", "Deplesi %", "Daya Hidup", "Cum Pakan", "gr/ekor/hari", "Cum Kons Pakan", "Karung", "ADG/PBBH", "FCR", "IP", "Prediksi", "Status Anomali", "Skor Anomali"})
			rowsMonit, err := db.Query(`SELECT monit.umur, monit.mati, monit.culing, monit.konsumsi, monit.bb_ekor, monit.sisa_ayam, monit.deplesi, monit.deplesi_persen, monit.dh, monit.cum_pakan, monit.gr_ekor_hari, monit.cum_kons_pakan, monit.karung, monit.adg_pbbh, monit.fcr, monit.ip, predict.predict, predict.anomali, predict.score FROM monit 
										left join predict on monit.id_monit = predict.monit_id WHERE id_lantai = ? 
										ORDER BY umur ASC`, idLantai)
			if err == nil {
				defer rowsMonit.Close()
				for rowsMonit.Next() {
					var umur, mati, culing, konsumsi, bb_ekor, sisa_ayam, deplesi, deplesi_persen, dh, cum_pakan, gr_ekor_hari, cum_kons_pakan, karung, adg_pbbh, fcr, ip, predict, anomali, score string
					err := rowsMonit.Scan(&umur, &mati, &culing, &konsumsi, &bb_ekor, &sisa_ayam, &deplesi, &deplesi_persen, &dh, &cum_pakan, &gr_ekor_hari, &cum_kons_pakan, &karung, &adg_pbbh, &fcr, &ip, &predict, &anomali, &score)
					if err == nil {
						writer.Write([]string{umur, mati, culing, konsumsi, bb_ekor, sisa_ayam, deplesi, deplesi_persen, dh, cum_pakan, gr_ekor_hari, cum_kons_pakan, karung, adg_pbbh, fcr, ip, predict, anomali, score})
					}
				}
			}

			conclusion, err := GenerateMonitoringConclusion(db, idLantai)
            if err == nil {
                writer.Write([]string{"KESIMPULAN DATA MONITORING"})
                writer.Write([]string{"Total Record", strconv.Itoa(conclusion["total_records"].(int))})
                writer.Write([]string{"Total Ayam Mati", strconv.Itoa(conclusion["total_mati"].(int))})
                writer.Write([]string{"Total Ayam Culling", strconv.Itoa(conclusion["total_culing"].(int))})
                writer.Write([]string{"BB Min/Ekor", strconv.Itoa(conclusion["min_bb"].(int))})
                writer.Write([]string{"BB Max/Ekor", strconv.Itoa(conclusion["max_bb"].(int))})
                writer.Write([]string{"Deplesi Rata-rata (%)", fmt.Sprintf("%.2f", conclusion["avg_deplesi"].(float64))})
                writer.Write([]string{"Daya Hidup Rata-rata (%)", fmt.Sprintf("%.2f", conclusion["avg_dh"].(float64))})
                writer.Write([]string{"FCR Rata-rata", fmt.Sprintf("%.2f", conclusion["avg_fcr"].(float64))})
                writer.Write([]string{"IP Rata-rata", fmt.Sprintf("%.2f", conclusion["avg_ip"].(float64))})
            }
			writer.Write([]string{}) // Baris kosong antar lantai
		}
		_, err = db.Exec("UPDATE kandang SET status = 1 WHERE id = ?", id_kandang)
		if err != nil {
			// Tidak perlu return, cukup log jika gagal update status
			// log.Printf("Gagal update status kandang: %v", err)
		}
	}
}

func ExportLantaiCSV(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		_, err := middleware.ValidateTokenFromQuery(r)
		if err != nil {
			http.Error(w, "Unauthorized", http.StatusUnauthorized)
			return
		}

		vars := mux.Vars(r)
		id_lantai := vars["id_lantai"]

		// Query info lantai
		var noLantai, jenisDoc, tglMasuk string
		var populasi int
		err = db.QueryRow(`SELECT no_lantai, jenisdoc, populasi, tgl_masuk FROM lantai WHERE id_lantai = ?`, id_lantai).
			Scan(&noLantai, &jenisDoc, &populasi, &tglMasuk)
		if err != nil {
			http.Error(w, "Lantai tidak ditemukan", http.StatusNotFound)
			return
		}

		// Query data OVK
		ovkrows, err := db.Query(`SELECT date, nama, jenis, dosis, jenis_dosis FROM ovk WHERE id_lantai =? ORDER BY date ASC`, id_lantai)
		if err != nil {
			http.Error(w, "Gagal mengambil data OVK", http.StatusInternalServerError)
			return
		}
		defer ovkrows.Close()

		// Query data penjarangan
		penjaranganRows, err := db.Query(`SELECT no, date, nama, ekor, kg, bw, umur, rerata FROM penjarangan WHERE id_lantai = ? ORDER BY date ASC`, id_lantai)
		if err != nil {
			http.Error(w, "Gagal mengambil data penjarangan", http.StatusInternalServerError)
			return
		}
		defer penjaranganRows.Close()

		// Query data monitoring
		rows, err := db.Query(`SELECT monit.umur, monit.mati, monit.culing, monit.konsumsi, monit.bb_ekor, monit.sisa_ayam, monit.deplesi, monit.deplesi_persen, monit.dh, monit.cum_pakan, monit.gr_ekor_hari, monit.cum_kons_pakan, monit.karung, monit.adg_pbbh, monit.fcr, monit.ip, predict.predict, predict.anomali, predict.score FROM monit left join predict on monit.id_monit = predict.monit_id WHERE id_lantai = ? ORDER BY umur ASC`, id_lantai)
		if err != nil {
			http.Error(w, "Gagal mengambil data monitoring", http.StatusInternalServerError)
			return
		}
		defer rows.Close()

		// Set header untuk download CSV
		w.Header().Set("Content-Type", "text/csv")
		w.Header().Set("Content-Disposition", "attachment;filename=panen_lantai_"+id_lantai+".csv")

		writer := csv.NewWriter(w)
		defer writer.Flush()

		// Tulis header info lantai
		writer.Write([]string{"Data Lantai"})
		writer.Write([]string{"No Lantai", "Jenis DOC", "Populasi", "Tanggal Masuk"})
		writer.Write([]string{noLantai, jenisDoc, strconv.Itoa(populasi), tglMasuk})
		writer.Write([]string{}) // Baris kosong

		writer.Write([]string{"Data OVK"})
		writer.Write([]string{"Tanggal", "Nama", "Jenis", "Dosis", "jenis_dosis"})
		for ovkrows.Next() {
			var date, nama, jenis, dosis, jenis_dosis string
			err := ovkrows.Scan(&date, &nama, &jenis, &dosis, &jenis_dosis)
			if err != nil {
				continue
			}
			writer.Write([]string{date, nama, jenis, dosis, jenis_dosis})
		}

		writer.Write([]string{}) // Baris kosong
		writer.Write([]string{"Data Penjarangan"})
		writer.Write([]string{"No DO", "Tanggal", "Nama Pembeli", "Ekor", "Kg", "BW", "Umur", "Umur Rata Rata"})
		for penjaranganRows.Next() {
			var noDo, date, nama, ekor, kg, bw, umur, rerata string
			err := penjaranganRows.Scan(&noDo, &date, &nama, &ekor, &kg, &bw, &umur, &rerata)
			if err != nil {
				continue
			}
			writer.Write([]string{noDo, date, nama, ekor, kg, bw, umur, rerata})
		}
		writer.Write([]string{}) // Baris kosong

		// Tulis header kolom monitoring
		writer.Write([]string{"Data Monitoring"})
		writer.Write([]string{"Umur", "Mati", "Culing", "Konsumsi", "BB/Ekor", "Sisa Ayam", "Deplesi", "Deplesi %", "Daya Hidup", "Cum Pakan", "gr/ekor/hari", "Cum Kons Pakan", "Karung", "ADG/PBBH", "FCR", "IP", "Prediksi", "Status Anomali", "Skor Anomali"})

		// Tulis data monitoring
		for rows.Next() {
			var umur, mati, culing, konsumsi, bb_ekor, sisa_ayam, deplesi, deplesi_persen, dh, cum_pakan, gr_ekor_hari, cum_kons_pakan, karung, adg_pbbh, fcr, ip, predict, anomali, score string
					err := rows.Scan(&umur, &mati, &culing, &konsumsi, &bb_ekor, &sisa_ayam, &deplesi, &deplesi_persen, &dh, &cum_pakan, &gr_ekor_hari, &cum_kons_pakan, &karung, &adg_pbbh, &fcr, &ip, &predict, &anomali, &score)
			if err != nil {
				continue
			}
			writer.Write([]string{umur, mati, culing, konsumsi, bb_ekor, sisa_ayam, deplesi, deplesi_persen, dh, cum_pakan, gr_ekor_hari, cum_kons_pakan, karung, adg_pbbh, fcr, ip, predict, anomali, score})
		}

		writer.Write([]string{}) // Baris kosong
        conclusion, err := GenerateMonitoringConclusion(db, id_lantai)
        if err == nil {
            writer.Write([]string{"KESIMPULAN DATA MONITORING"})
            writer.Write([]string{"Total Record", strconv.Itoa(conclusion["total_records"].(int))})
            writer.Write([]string{"Total Ayam Mati", strconv.Itoa(conclusion["total_mati"].(int))})
            writer.Write([]string{"Total Ayam Culling", strconv.Itoa(conclusion["total_culing"].(int))})
            writer.Write([]string{"BB Min/Ekor", strconv.Itoa(conclusion["min_bb"].(int))})
            writer.Write([]string{"BB Max/Ekor", strconv.Itoa(conclusion["max_bb"].(int))})
            writer.Write([]string{"Deplesi Rata-rata (%)", fmt.Sprintf("%.2f", conclusion["avg_deplesi"].(float64))})
            writer.Write([]string{"Daya Hidup Rata-rata (%)", fmt.Sprintf("%.2f", conclusion["avg_dh"].(float64))})
            writer.Write([]string{"FCR Rata-rata", fmt.Sprintf("%.2f", conclusion["avg_fcr"].(float64))})
            writer.Write([]string{"IP Rata-rata", fmt.Sprintf("%.2f", conclusion["avg_ip"].(float64))})
        }
	}
}