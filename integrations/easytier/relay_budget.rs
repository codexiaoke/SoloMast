// SoloMast additions for the dedicated Linux relay, 2027-01-01.
use std::time::Duration;
use tokio::io::{AsyncReadExt, AsyncWriteExt};
use tokio::net::UnixStream;
use tokio::sync::Mutex;
use tokio::time::timeout;

static CONNECTION: Mutex<Option<UnixStream>> = Mutex::const_new(None);

pub(crate) async fn admit(bytes: u64) -> bool {
    // A cancelled read must never leave a grant for the next packet.
    let mut connection = CONNECTION.lock().await;
    let reply = timeout(Duration::from_secs(3), async {
        let mut stream = match connection.take() {
            Some(stream) => stream,
            None => UnixStream::connect("budget.sock").await?,
        };
        stream.write_u64(bytes).await?;
        let granted = stream.read_u8().await?;
        *connection = Some(stream);
        Ok::<_, std::io::Error>(granted)
    })
    .await;
    match reply {
        Ok(Ok(1)) => true,
        Ok(Ok(0)) => false,
        // Withdraw this route if the supervisor can no longer account for traffic.
        _ => std::process::exit(1),
    }
}
