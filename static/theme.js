document.addEventListener("DOMContentLoaded", function () {
    const btn = document.getElementById("themeToggle");
    if (!btn) return;

    // load saved theme
    if (localStorage.getItem("theme") === "dark") {
        document.body.classList.add("dark");
        btn.innerText = "☀️";
    }

    btn.addEventListener("click", function () {
        document.body.classList.toggle("dark");

        if (document.body.classList.contains("dark")) {
            localStorage.setItem("theme", "dark");
            btn.innerText = "☀️";
        } else {
            localStorage.setItem("theme", "light");
            btn.innerText = "🌙";
        }
    });
});