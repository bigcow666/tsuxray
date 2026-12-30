package cc.bgb.tsuxray;

import java.io.File;
import java.io.FileOutputStream;
import java.io.IOException;
import java.nio.charset.StandardCharsets;
import java.nio.file.AtomicMoveNotSupportedException;
import java.nio.file.Files;
import java.nio.file.StandardCopyOption;

/**
 * Atomic whole-file write, pure java.io and unit-testable:
 * write a sibling temp file, fsync, rename over the target.
 * The target is never truncated in place, so a crash or a
 * failed write leaves the previous config (which the
 * persisted-recovery stack may still point at) intact.
 * Config files carry the node password: temp file is
 * owner-only where the filesystem honours it.
 */
final class AtomicFile {
    private AtomicFile() {}

    static void write(File target, String content) throws IOException {
        write(target, content.getBytes(StandardCharsets.UTF_8));
    }

    static void write(File target, byte[] data) throws IOException {
        File dir = target.getAbsoluteFile().getParentFile();
        File tmp = new File(dir, target.getName() + ".tmp");
        try {
            try (FileOutputStream out = new FileOutputStream(tmp)) {
                out.write(data);
                out.flush();
                out.getFD().sync();
            }
            tmp.setReadable(false, false);
            tmp.setWritable(false, false);
            tmp.setReadable(true, true);
            tmp.setWritable(true, true);
            try {
                Files.move(tmp.toPath(), target.toPath(),
                        StandardCopyOption.ATOMIC_MOVE,
                        StandardCopyOption.REPLACE_EXISTING);
            } catch (AtomicMoveNotSupportedException e) {
                if (!tmp.renameTo(target)) {
                    throw new IOException("rename " + tmp.getName()
                            + " -> " + target.getName() + " failed");
                }
            }
        } catch (IOException | RuntimeException e) {
            tmp.delete();
            throw e;
        }
    }
}
