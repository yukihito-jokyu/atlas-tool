const weekdays = ["日", "月", "火", "水", "木", "金", "土"];
const timeDigits = 2;

function twoDigits(value: number) {
  return String(value).padStart(timeDigits, "0");
}

// 晴天の日付の書き方。この PC の日付で出す
function dateOf(time: Date) {
  return `${time.getMonth() + 1}月${time.getDate()}日(${weekdays[time.getDay()]})`;
}

// ブランチには何年も前のものがあるので、今年でなければ年を付ける
export function formatDate(value: string) {
  const time = new Date(value);
  const year = time.getFullYear();
  return `${year === new Date().getFullYear() ? "" : `${year}年`}${dateOf(time)}`;
}

export function formatTime(value: string) {
  const time = new Date(value);
  return `${dateOf(time)} ${twoDigits(time.getHours())}:${twoDigits(time.getMinutes())}`;
}
