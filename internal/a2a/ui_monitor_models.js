window.bindModelCatalog = ($, authHeaders) => {
  const button = $("catalogFetch");
  const status = $("catalogStatus");
  const models = $("catalogModels");
  let pending;

  const clear = () => {
    pending?.abort();
    pending = undefined;
    button.disabled = false;
    status.textContent = "";
    models.replaceChildren();
    models.hidden = true;
  };

  button.onclick = async () => {
    clear();
    const request = new AbortController();
    pending = request;
    button.disabled = true;
    status.textContent = "모델 목록을 조회하는 중입니다.";
    try {
      const response = await fetch("/monitor/models", { headers: authHeaders(), signal: request.signal });
      if ([401, 403].includes(response.status)) throw new Error("접속 설정에서 모니터 토큰을 확인하세요.");
      if (response.status === 503) throw new Error("서버에서 모델 목록을 설정해야 합니다.");
      if (!response.ok) throw new Error("게이트웨이에서 모델 목록을 가져오지 못했습니다.");
      const catalog = await response.json();
      if (pending !== request) return;
      const items = catalog.data.map(({ id }) => {
        const item = document.createElement("li");
        item.textContent = id;
        return item;
      });
      models.replaceChildren(...items);
      models.hidden = items.length === 0;
      status.textContent = items.length ? `${catalog.name} · ${items.length}개` : "표시할 모델이 없습니다.";
    } catch (error) {
      if (pending === request) status.textContent = error.message;
    } finally {
      if (pending === request) {
        pending = undefined;
        button.disabled = false;
      }
    }
  };
  return clear;
};
