const baseBg = [116, 126, 146]; // #747e92
const modsBg = [43, 49, 63]; // #2b313f
const mix = (a, b, p) => Math.round(a * (1 - p) + b * p);
console.log(
  mix(baseBg[0], modsBg[0], 0.15),
  mix(baseBg[1], modsBg[1], 0.15),
  mix(baseBg[2], modsBg[2], 0.15)
);
