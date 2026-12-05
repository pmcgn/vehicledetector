// Keyboard marking: q/w/e for the first spot, a/s/d for the second, Enter saves.
"use strict";
document.addEventListener("keydown", (event) => {
  if (event.ctrlKey || event.metaKey || event.altKey) return;
  const form = document.getElementById("marks");
  if (event.key === "Enter") {
    event.preventDefault();
    form.requestSubmit();
    return;
  }
  const input = form.querySelector('input[data-key="' + CSS.escape(event.key.toLowerCase()) + '"]');
  if (input) input.checked = true;
});
