// 層の間の溝で、縦の線（幹）に左右の道を割り当てる（#67）
// source は、幹を分け合う線のうち、初めに見た線の出る元
export type Trunk = { source: number; exits: number[]; enters: number[]; low: number; high: number };

const searchedTrunks = 200;
export const same = 0.5;

export function near(a: number, b: number) {
  return Math.abs(a - b) <= same;
}

function inside(value: number, trunk: Trunk) {
  return value > trunk.low + same && value < trunk.high - same;
}

// left を right より左の道に置いたときに、縦の線と横の線が交わる数
function trackCost(left: Trunk, right: Trunk) {
  return right.exits.filter((y) => inside(y, left)).length + left.enters.filter((y) => inside(y, right)).length;
}

function apart(x: Trunk, y: Trunk) {
  return x.high < y.low - 1 || y.high < x.low - 1;
}

// 交差が最も少ない位置へ、上から 1 つずつ差し込む。差し込む位置を 1 つ右へ動かすと、
// 越えた幹との左右だけが入れ替わるので、交差の数は差分で数える
function trackOrder(sorted: Trunk[]) {
  const order: Trunk[] = [];
  for (const trunk of sorted) {
    const touching = order.map((other) => !apart(other, trunk));
    let cost = 0;
    for (const [i, other] of order.entries()) {
      cost += touching[i] ? trackCost(trunk, other) : 0;
    }
    let best = 0;
    let fewest = cost;
    for (const [i, other] of order.entries()) {
      cost += touching[i] ? trackCost(other, trunk) - trackCost(trunk, other) : 0;
      if (cost < fewest) {
        fewest = cost;
        best = i + 1;
      }
    }
    order.splice(best, 0, trunk);
  }
  return order;
}

// 縦の範囲が重ならない幹どうしは、同じ道に置く
export function assignTracks(trunks: Trunk[]) {
  const sorted = trunks.toSorted((x, y) => x.low - y.low || x.high - y.high);
  // 幹が多いときは、差し込む位置を探す手間（幹の数の 2 乗）を省き、上から順に並べる
  const searched = sorted.length <= searchedTrunks;
  const order = searched ? trackOrder(sorted) : sorted;
  const tracks = new Map<number, number>();
  let placed: Trunk[] = [];
  for (const trunk of order) {
    // 上から順に並べたときは、上で終わった幹は、後の幹と重ならない
    if (!searched) {
      placed = placed.filter((other) => other.high >= trunk.low - 1);
    }
    let track = 0;
    for (const other of placed) {
      if (!apart(other, trunk)) {
        track = Math.max(track, (tracks.get(other.source) ?? 0) + 1);
      }
    }
    tracks.set(trunk.source, track);
    placed.push(trunk);
  }
  return tracks;
}
