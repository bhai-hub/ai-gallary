package ai

import "google.golang.org/genai"

// BuildAssistantTools declares all authorized, parameter-typed backend tools available to the Gemini assistant.
func BuildAssistantTools() []*genai.Tool {
	return []*genai.Tool{
		{
			FunctionDeclarations: []*genai.FunctionDeclaration{
				{
					Name:        "search_photos",
					Description: "Search the authenticated user's photo library using semantic + keyword search and optional category or date filters.",
					Parameters: &genai.Schema{
						Type: genai.TypeObject,
						Properties: map[string]*genai.Schema{
							"query":    {Type: genai.TypeString, Description: "Natural language or keyword search query."},
							"category": {Type: genai.TypeString, Description: "Optional category name (e.g. Travel, Nature, Food, Animals, Documents, Screenshots)."},
							"limit":    {Type: genai.TypeInteger, Description: "Max results to return (1-30)."},
						},
						Required: []string{"query"},
					},
				},
				{
					Name:        "get_photo_details",
					Description: "Retrieve detailed metadata, EXIF, tags, and AI description for a single photo owned by the user.",
					Parameters: &genai.Schema{
						Type: genai.TypeObject,
						Properties: map[string]*genai.Schema{
							"photo_id": {Type: genai.TypeString, Description: "UUID of the photo."},
						},
						Required: []string{"photo_id"},
					},
				},
				{
					Name:        "list_albums",
					Description: "List all albums owned by the user along with photo counts.",
					Parameters: &genai.Schema{
						Type:       genai.TypeObject,
						Properties: map[string]*genai.Schema{},
					},
				},
				{
					Name:        "get_album_details",
					Description: "Get metadata and photos inside a specific album owned by the user.",
					Parameters: &genai.Schema{
						Type: genai.TypeObject,
						Properties: map[string]*genai.Schema{
							"album_id": {Type: genai.TypeString, Description: "UUID of the album."},
						},
						Required: []string{"album_id"},
					},
				},
				{
					Name:        "create_album",
					Description: "Create a new album for the authenticated user and optionally add photo IDs to it.",
					Parameters: &genai.Schema{
						Type: genai.TypeObject,
						Properties: map[string]*genai.Schema{
							"title":       {Type: genai.TypeString, Description: "Album name."},
							"description": {Type: genai.TypeString, Description: "Optional album description."},
							"photo_ids":   {Type: genai.TypeArray, Items: &genai.Schema{Type: genai.TypeString}, Description: "Optional photo UUIDs to add."},
						},
						Required: []string{"title"},
					},
				},
				{
					Name:        "add_photos_to_album",
					Description: "Add one or more user-owned photos to an existing album.",
					Parameters: &genai.Schema{
						Type: genai.TypeObject,
						Properties: map[string]*genai.Schema{
							"album_id":  {Type: genai.TypeString},
							"photo_ids": {Type: genai.TypeArray, Items: &genai.Schema{Type: genai.TypeString}},
						},
						Required: []string{"album_id", "photo_ids"},
					},
				},
				{
					Name:        "remove_photos_from_album",
					Description: "Remove one or more photos from an existing album (does not delete the photos).",
					Parameters: &genai.Schema{
						Type: genai.TypeObject,
						Properties: map[string]*genai.Schema{
							"album_id":  {Type: genai.TypeString},
							"photo_ids": {Type: genai.TypeArray, Items: &genai.Schema{Type: genai.TypeString}},
						},
						Required: []string{"album_id", "photo_ids"},
					},
				},
				{
					Name:        "find_duplicates",
					Description: "Find exact (SHA-256) and visually similar (perceptual hash) duplicate photo clusters and estimated storage savings.",
					Parameters: &genai.Schema{
						Type:       genai.TypeObject,
						Properties: map[string]*genai.Schema{},
					},
				},
				{
					Name:        "get_storage_usage",
					Description: "Get current cloud storage quota, used bytes, trashed bytes, photo count, and largest photos.",
					Parameters: &genai.Schema{
						Type:       genai.TypeObject,
						Properties: map[string]*genai.Schema{},
					},
				},
				{
					Name:        "suggest_albums",
					Description: "Suggest smart albums based on the user's photo categories, dates, locations, and tags.",
					Parameters: &genai.Schema{
						Type:       genai.TypeObject,
						Properties: map[string]*genai.Schema{},
					},
				},
				{
					Name:        "generate_photo_description",
					Description: "Fetch or trigger a fresh AI description for a specific photo owned by the user.",
					Parameters: &genai.Schema{
						Type: genai.TypeObject,
						Properties: map[string]*genai.Schema{
							"photo_id": {Type: genai.TypeString},
						},
						Required: []string{"photo_id"},
					},
				},
				{
					Name:        "get_recent_uploads",
					Description: "Retrieve the user's most recently uploaded photos.",
					Parameters: &genai.Schema{
						Type: genai.TypeObject,
						Properties: map[string]*genai.Schema{
							"limit": {Type: genai.TypeInteger, Description: "Number of recent photos (1-30)."},
						},
					},
				},
				{
					Name:        "get_favorite_photos",
					Description: "Retrieve the user's favorited photos.",
					Parameters: &genai.Schema{
						Type: genai.TypeObject,
						Properties: map[string]*genai.Schema{
							"limit": {Type: genai.TypeInteger, Description: "Number of favorite photos (1-30)."},
						},
					},
				},
				{
					Name:        "request_delete_photos",
					Description: "Create a pending user confirmation request to move specific photos to Trash (never deletes immediately).",
					Parameters: &genai.Schema{
						Type: genai.TypeObject,
						Properties: map[string]*genai.Schema{
							"photo_ids": {Type: genai.TypeArray, Items: &genai.Schema{Type: genai.TypeString}},
							"reason":    {Type: genai.TypeString},
						},
						Required: []string{"photo_ids"},
					},
				},
				{
					Name:        "request_create_public_share",
					Description: "Create a pending user confirmation request to generate a public sharing link for photos or an album.",
					Parameters: &genai.Schema{
						Type: genai.TypeObject,
						Properties: map[string]*genai.Schema{
							"title":     {Type: genai.TypeString},
							"album_id":  {Type: genai.TypeString},
							"photo_ids": {Type: genai.TypeArray, Items: &genai.Schema{Type: genai.TypeString}},
						},
						Required: []string{"title"},
					},
				},
			},
		},
	}
}
