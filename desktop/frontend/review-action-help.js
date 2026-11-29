export function addReviewActionHelp(actions, stop) {
  const $ = (id) => document.getElementById(id);
  const help = $("matchActionHelp");
  for (const [id, [title, description]] of Object.entries(actions)) {
    const button = document.createElement("button");
    button.type = "button";
    button.className = "matchActionInfo";
    button.setAttribute("aria-label", `Help for ${title}`);
    button.title = `Help for ${title}`;
    button.innerHTML = '<svg width="14" height="14" viewBox="0 0 16 16" fill="none" stroke="currentColor" aria-hidden="true"><circle cx="8" cy="8" r="6"/><path d="M8 7v4M8 4.5v1"/></svg>';
    button.onclick = () => {
      stop();
      $("matchActionHelpTitle").textContent = title;
      $("matchActionHelpDescription").textContent = description;
      help.showModal();
    };
    $(id).after(button);
  }
}
