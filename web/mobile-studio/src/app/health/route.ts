import meta from "../../../package.json";
export function GET(){return Response.json({application:"mobile-app-studio",version:meta.version,status:"serving"});}
