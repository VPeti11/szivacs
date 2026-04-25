# 📚 Szivacs

Ez egy Go alapú webes iskolai rendszer, amely órarendeket, tanárokat, diákokat és jelenléti adatokat kezel, valamint exportál CSV-be.

---

## Funkciók

### Diákok
- Órarend megtekintése osztály szerint
- Heti bontás (A / B hét)
- Tanári órarend megtekintése

### Tanárok
- Saját órarend megtekintése
- Órarend exportálása CSV-be

### Admin
- Órák hozzáadása / törlése
- Felhasználók kezelése
- Diákok kezelése
- Teljes rendszer admin panel

### Jelenlét rendszer
- Hiányzások kezelése
- Házi feladat és felszerelés jelölés
- Napi nyilvántartás

### Export
- Órarend export CSV-be (osztály / tanár)
- Excel kompatibilis UTF-8 + BOM
- Magyar (EU) `;` elválasztó

---

## Technológia

- Go (net/http)
- SQLite (modernc.org/sqlite)
- HTML templating (html/template)
- bcrypt (jelszó hash)
- Session alapú autentikáció (in-memory)

---

## Adatbázis

### Táblák:

- `users` – felhasználók (admin / teacher / student)
- `lessons` – órarend adatok
- `students` – diákok
- `attendance` – jelenlét

---

## Login rendszer

- bcrypt hashelt jelszavak
- session cookie alapú bejelentkezés
- szerepkörök:
  - `admin`
  - `teacher`
  - `student`

---

## CSV export

### Osztály export:
```

Nap;Óra;Tantárgy;Tanár;Terem
Hétfő;1;Elektro;Nagy János;M3

```

### Tanár export:
```

Nap;Óra;Tantárgy;Osztály;Terem
Hétfő;1;Matematika;10A;101

````

✔ UTF-8 BOM támogatás  
✔ Excel kompatibilis  
✔ magyar ékezetek helyesen jelennek meg  

---

## UI

- Dark mode támogatás
- Kártyás layout
- Grid alapú órarend
- Fix export gomb
- Egységes design rendszer (`style.css`)

---

## Dark Mode

- localStorage-ban mentve
- 🌙 / ☀️ toggle
- minden oldal támogatja
- `.dark` body class alapú rendszer

---

## Futtatás


    go run main.go (vagy csak a szivacs fájl futtatása)


Alapértelmezett port:


http://localhost:8075


---

## Megjegyzés

* Első indításkor setup oldal jelenik meg
* Admin felhasználó kötelező
* Session memória alapú (restart = logout)

---

## Készítette

VPETI

### Licenc

CC BY-NC-ND 4.0 (https://creativecommons.org/licenses/by-nc-nd/4.0/deed.hu) , ez a program összes verziójára vonatkozik visszafele is, azaz: Nevezd meg! - Ne add el! - Ne változtasd!