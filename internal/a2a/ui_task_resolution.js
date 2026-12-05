window.monitorTaskResolution = (() => {
  const $ = (id) => document.getElementById(id);
  const dialog = $("resolutionDialog");
  const form = $("resolutionForm");
  const outcome = $("resolutionOutcome");
  const next = form.elements.next_task_id;
  let taskId = "";
  let saving = false;
  let opener;
  const labels = { completed: "완료", canceled: "취소", "handed-off": "이어받기 연결" };

  function configureSuccessor() {
    const show = outcome.value === "handed-off";
    $("resolutionSuccessor").hidden = !show;
    next.required = show;
  }

  function setError(message) {
    $("resolutionError").textContent = message;
    $("resolutionError").hidden = !message;
  }

  function bind(resolve) {
    document.addEventListener("click", (event) => {
      const button = event.target.closest("[data-resolve-task]");
      if (!button || saving || dialog.open) return;
      taskId = button.dataset.resolveTask;
      opener = button;
      $("resolutionTask").textContent = taskId;
      form.reset();
      configureSuccessor();
      setError("");
      dialog.showModal();
    });
    outcome.onchange = configureSuccessor;
    $("dismissResolution").onclick = () => dialog.close();
    dialog.oncancel = (event) => { if (saving) event.preventDefault(); };
    dialog.onclose = () => {
      if (opener && !opener.isConnected) $("detailHeading").focus();
      opener = undefined;
    };
    form.onsubmit = async (event) => {
      event.preventDefault();
      if (saving) return;
      saving = true;
      $("saveResolution").disabled = $("dismissResolution").disabled = true;
      const submitted = Object.fromEntries(new FormData(form));
      if (submitted.outcome !== "handed-off") delete submitted.next_task_id;
      setError("");
      try {
        await resolve(taskId, submitted);
        if (dialog.open) dialog.close();
      } catch (error) {
        if (dialog.open) setError(error.message);
      } finally {
        saving = false;
        $("saveResolution").disabled = $("dismissResolution").disabled = false;
      }
    };
  }

  function clear() {
    opener = undefined;
    if (dialog.open) dialog.close();
    taskId = "";
    form.reset();
    setError("");
  }

  function history(record, esc, fullTime) {
    if (!record) return "";
    const details = [labels[record.outcome], record.resolved_by, fullTime(record.resolved_at)].filter(Boolean);
    return `<section><h3>종결 기록</h3>
      <p class="muted">${esc(details.join(" · "))}</p>
      <p>${esc(record.reason)}</p><pre>${esc(record.evidence)}</pre>
      ${record.next_task_id ? `<p class="mono">이어받은 작업 ${esc(record.next_task_id)}</p>` : ""}
    </section>`;
  }

  return { bind, clear, history };
})();
