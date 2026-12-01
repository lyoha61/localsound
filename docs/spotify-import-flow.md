```mermaid
sequenceDiagram
    autonumber
    actor Client as Мобильный клиент
    participant Ctrl as song.Controller
    participant Svc as song.Service
    participant DB as PostgreSQL
    participant Queue as chan importQueue
    participant Worker as song.Worker
    participant YTDLP as ytdlp / SoundCloud & YouTube

    Client->>Ctrl: POST /api/songs/import/spotify (tracks)
    Ctrl->>Ctrl: Валидация + ToTasks()
    Ctrl->>Svc: QueueBatchImport(tasks)
    Svc->>DB: FindExistingSpotifyIDs(spotifyIDs)
    DB-->>Svc: existingIDs
    Svc->>Queue: Запись только новых задач (дедупликация)
    Ctrl-->>Client: 202 Accepted

    loop Фоновая обработка очереди
        Worker->>Queue: Чтение ImportTask
        Worker->>YTDLP: SearchPlatform(SoundCloud, limit=1)
        alt Не найдено на SoundCloud
            Worker->>YTDLP: SearchPlatform(YouTube, limit=5) + matchByDuration
        end
        Worker->>YTDLP: Download(URL, format)
        alt Ошибка скачивания SoundCloud (например, DRM)
            Worker->>YTDLP: SearchPlatform(YouTube, limit=5) + matchByDuration
            Worker->>YTDLP: Download(YouTube URL, format)
        end
        Worker->>DB: song.Service.Create (songs + song_files + spotify_id)
    end

    loop Поллинг клиента
        Client->>Ctrl: GET /api/songs
        Ctrl->>DB: Получить список треков
        DB-->>Client: []SongDto (с id и spotifyId)
        Client->>Ctrl: GET /api/songs/{id}/file
        Ctrl-->>Client: Аудиофайл (http.ServeFile)
    end
```