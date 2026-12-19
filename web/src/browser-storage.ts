// 図の見方を覚えるための localStorage。使えないブラウザでは、触るだけで例外になることがある
export function loadText(key: string) {
  try {
    return localStorage.getItem(key) ?? "";
  } catch {
    return "";
  }
}

export function saveText(key: string, value: string) {
  try {
    localStorage.setItem(key, value);
  } catch {
    // 覚えられなくても、図は出せる
  }
}
