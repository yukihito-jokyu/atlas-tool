const weekdays = ["日", "月", "火", "水", "木", "金", "土"];
const timeDigits = 2;

function twoDigits(value: number) {
  return String(value).padStart(timeDigits, "0");
}

// 晴天の日付の書き方。解析した PC の時刻で出す
export function formatTime(value: string) {
  const time = new Date(value);
  const date = `${time.getMonth() + 1}月${time.getDate()}日(${weekdays[time.getDay()]})`;
  return `${date} ${twoDigits(time.getHours())}:${twoDigits(time.getMinutes())}`;
}
