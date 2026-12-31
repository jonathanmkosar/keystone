package turn

// A tool's description is written for the model that calls it: it says
// "call it first" and "the person". The people of an install read these
// instead, on the Approvals screen of the web app and of the phone's
// (decision 1089): a plain name, and what the tool does in one short line.
// A connector's own tool has none, and a screen cuts its description short.
type toolWords struct{ Title, Summary string }

var ownToolWords = map[string]toolWords{
	"allow_task":            {"Skip the review", "Asks you once, then runs a task's steps without asking for a while."},
	"open_attached_chat":    {"Read an attached chat", "Opens the rest of a chat you attached."},
	"create_artifact":       {"Make an artifact", "Makes a document, page, picture or program beside the chat."},
	"create_schedule":       {"Make a scheduled task", "Sets up a prompt that runs by itself at the times you choose."},
	"change_schedule":       {"Change a scheduled task", "Edits, pauses, runs or deletes a scheduled task you have."},
	"current_time":          {"Check the time", "Reads today's date and the time."},
	"get_location":          {"Use your location", "Reads roughly where you are."},
	"knowledge_read_page":   {"Read a memory page", "Reads one page of your knowledge store."},
	"knowledge_read_source": {"Read a source", "Reads one source kept in your knowledge store."},
	"knowledge_search":      {"Search your memory", "Finds pages and sources in your knowledge store."},
	"list_schedules":        {"List scheduled tasks", "Reads the scheduled tasks you have."},
	"read_money":            {"Read your money", "Reads your balances, totals and transactions. It changes nothing."},
	"load_skill":            {"Read a skill", "Reads how you want a kind of work done, before starting on it."},
	"save_skill":            {"Keep a skill", "Writes down how a kind of work is done. You read it first, each time."},
	"save_hook":             {"Keep a hook", "Sets a standing check on what the agent may do. You read it first, each time."},
	"load_tools":            {"Load a connector's tools", "Reads how a connector's tools work before using them."},
	"propose_research":      {"Suggest research", "Offers a longer, cited report. You decide whether it starts."},
	"read_artifact":         {"Read an artifact", "Reads what was made in this chat."},
	"read_chat":             {"Read an earlier chat", "Opens one of your own chats."},
	"run_code":              {"Run code", "Runs code it wrote, sealed off, to count, compute or convert."},
	"run_subagents":         {"Start sub-agents", "Has helpers work on parts of a task at the same time."},
	"save_search_key":       {"Save a search key", "Keeps a search service's key in your vault, so web search works."},
	"search_chats":          {"Search your chats", "Finds things said in your earlier chats."},
	"start_background_task": {"Start a background task", "Does work in a chat of its own while you carry on."},
	"update_artifact":       {"Change an artifact", "Writes a new version. Every earlier one is kept."},
	"web_fetch":             {"Read a web page", "Opens one public page and reads its text."},
	"web_search":            {"Search the web", "Looks up public information on the web."},

	"weather_air_quality": {"Air quality", "Reads how clean the air is at a place now."},
	"weather_alerts":      {"Weather alerts", "Reads the weather warnings for a place."},
	"weather_current":     {"Weather now", "Reads the weather at a place now."},
	"weather_forecast":    {"Forecast", "Reads the coming days' weather for a place."},
	"weather_history":     {"Past weather", "Reads what the weather was on past days."},

	"gmail_search":          {"Search your mail", "Finds emails in your Gmail."},
	"gmail_read":            {"Read an email", "Opens one email."},
	"gmail_draft":           {"Draft an email", "Writes a draft in your Gmail and sends nothing."},
	"gmail_send":            {"Send an email", "Sends an email from your account."},
	"calendar_list_events":  {"Read your calendar", "Lists the events in your calendar."},
	"calendar_get_event":    {"Read an event", "Opens one event in your calendar."},
	"calendar_create_event": {"Add an event", "Puts a new event in your calendar."},
	"calendar_update_event": {"Change an event", "Changes an event in your calendar."},
	"calendar_delete_event": {"Delete an event", "Takes an event out of your calendar."},
}
