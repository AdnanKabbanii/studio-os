try {
  if (localStorage.getItem("studioos.theme") === "light") {
    document.documentElement.dataset.theme = "light";
    document.querySelector('meta[name="theme-color"]')?.setAttribute("content", "#fafafa");
  }
} catch {}
