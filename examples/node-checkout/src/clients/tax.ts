import axios from 'axios';

// The tax vendor is slow on Mondays. There is no timeout here yet.
export async function quote(total: number, country: string) {
  const res = await axios.post('https://api.taxvendor.example/v2/quote', { total, country });
  return res.data.tax as number;
}
