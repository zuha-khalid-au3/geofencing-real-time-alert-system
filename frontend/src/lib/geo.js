export const CATEGORIES = ['delivery_zone', 'restricted_zone', 'toll_zone', 'customer_area'];

export function closePolygon(points) {
  if (points.length < 3) throw new Error('Draw at least 3 points on the map');
  const first = points[0];
  const last = points[points.length - 1];
  if (first[0] === last[0] && first[1] === last[1]) return points;
  return [...points, first];
}
