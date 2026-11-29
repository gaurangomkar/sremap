export async function GET(req: Request) {
  return Response.json({});
}
export const DELETE = async () => new Response(null, { status: 204 });
