import { anyApi, cronJobs } from "convex/server";

const crons = cronJobs();
crons.interval("run Realm workers", { minutes: 1 }, anyApi.jobs.tick);
export default crons;
