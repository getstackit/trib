// A hidden tab shouldn't keep playing while another example is visible.
document.querySelector(".terminal")?.addEventListener("change", event => {
  for (const video of event.currentTarget.querySelectorAll("video")) video.pause();
});

document.addEventListener("click", event => {
  const block = event.target.closest("[data-md-type=copy]")?.closest(".highlight");
  if (block?.querySelector("code")?.textContent.trim() === "go install github.com/getstackit/trib@main") {
    window.umami?.track("copy-install");
  }
});
