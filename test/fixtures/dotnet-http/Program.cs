// Plain ASP.NET Core minimal API with no OpenTelemetry code or packages:
// the instrumentation is attached from the outside by dtwiz.
var port = Environment.GetEnvironmentVariable("TEST_DOTNET_APP_PORT") ?? "18083";

var builder = WebApplication.CreateBuilder(args);
builder.WebHost.UseUrls($"http://localhost:{port}");

var app = builder.Build();
app.MapGet("/", () => "OK");
app.Run();
