// 線形合同法の係数。決まった種から、毎回同じ図を作る
const multiplier = 1_103_515_245;
const increment = 12_345;
const modulus = 2_147_483_648;

export function random(seed: number) {
  let state = seed;
  return () => {
    state = (state * multiplier + increment) % modulus;
    return state / modulus;
  };
}
