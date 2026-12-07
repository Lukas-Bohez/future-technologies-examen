export function legPose(thigh,shin,forward,down){
  const distance=Math.max(Math.abs(thigh-shin)+.001,Math.min(thigh+shin-.001,Math.hypot(forward,down)));
  const hip=Math.atan2(-forward,down)-Math.acos((thigh*thigh+distance*distance-shin*shin)/(2*thigh*distance));
  const knee=Math.PI-Math.acos((thigh*thigh+shin*shin-distance*distance)/(2*thigh*shin));
  return {hip,knee,ankle:-hip-knee};
}
