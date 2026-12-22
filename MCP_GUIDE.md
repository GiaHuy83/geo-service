# Geo Service — MCP Server Guide

Connect any AI Agent via Streamable HTTP (`/mcp`) using `mcp.example.json`:
```json
{
  "mcpServers": {
    "geo-service": {
      "url": "http://localhost:8084/mcp",
      "headers": { "X-API-Key": "geo-dev-key-change-me" }
    }
  }
}
```
Tools: `check_health`, `get_route`, `calculate_shipping_fee`, `geocode_address`, `get_integration_guide`.
